package webpush

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/AFSlayer/antigravity-server/internal/lsproc"
)

// Sender broadcasts notifications to subscribed devices and prunes expired
// subscriptions (HTTP 404/410).
type Sender struct {
	vapid        *VAPIDKeys
	store        *Store
	apns         *APNSSender
	fcm          *FCMSender
	liveActivity *LiveActivityDispatcher
	subject      string
	client       *http.Client
	sendFn       func(ctx context.Context, client *http.Client, vapid *VAPIDKeys, sub Subscription, note Notification) error
}

// NewSender creates a push sender backed by vapid and store.
func NewSender(vapid *VAPIDKeys, store *Store) *Sender {
	s := &Sender{
		vapid:   vapid,
		store:   store,
		subject: defaultVAPIDSubject,
		client:  &http.Client{Timeout: 15 * time.Second},
	}
	s.sendFn = func(ctx context.Context, client *http.Client, v *VAPIDKeys, sub Subscription, note Notification) error {
		return SendWithSubject(ctx, client, v, s.subject, sub, note)
	}
	return s
}

// WithPublicURL derives a valid public HTTPS VAPID subject from publicURL when
// available (e.g. "https://mac.ngrok.ydlims.net:8444" -> "https://mac.ngrok.ydlims.net"),
// falling back to defaultVAPIDSubject for private/local addresses.
func (s *Sender) WithPublicURL(publicURL string) *Sender {
	u, err := url.Parse(strings.TrimSpace(publicURL))
	if err != nil || u.Scheme != "https" {
		return s
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || net.ParseIP(host) != nil {
		return s
	}
	s.subject = "https://" + host
	return s
}

// WithAPNS attaches a native iOS APNs sender so broadcasts reach both PWA
// Web Push subscribers and native iOS companion app devices.
func (s *Sender) WithAPNS(apns *APNSSender) *Sender {
	s.apns = apns
	return s
}

// APNS returns the configured native iOS APNs sender, if any.
func (s *Sender) APNS() *APNSSender {
	return s.apns
}

// WithFCM attaches a native Android FCM sender so broadcasts also reach
// registered Android app devices.
func (s *Sender) WithFCM(fcm *FCMSender) *Sender {
	s.fcm = fcm
	return s
}

// FCM returns the native Android FCM sender, if any.
func (s *Sender) FCM() *FCMSender {
	return s.fcm
}

// WithLiveActivity attaches an APNs Live Activity dispatcher for Dynamic Island
// and Lock Screen live status cards.
func (s *Sender) WithLiveActivity(la *LiveActivityDispatcher) *Sender {
	s.liveActivity = la
	return s
}

// LiveActivity returns the configured Live Activity dispatcher, if any.
func (s *Sender) LiveActivity() *LiveActivityDispatcher {
	return s.liveActivity
}

// SubscriberCount returns the total number of active push targets (Web Push +
// native iOS APNs + Live Activity when configured).
func (s *Sender) SubscriberCount() int {
	n := 0
	if s.store != nil {
		n += s.store.Count()
	}
	if s.apns != nil && s.apns.Configured() && s.apns.Store() != nil {
		n += s.apns.Store().Count()
	}
	if s.fcm != nil && s.fcm.Configured() && s.fcm.Store() != nil {
		n += s.fcm.Store().Count()
	}
	if s.liveActivity != nil && s.liveActivity.Active() {
		n += s.liveActivity.Store().ActiveTargetCount()
	}
	return n
}

// Broadcast sends note to all subscribed devices (Web Push + native APNs).
// Returns how many succeeded and the last error if any failed.
func (s *Sender) Broadcast(ctx context.Context, note Notification) (sent int, lastErr error) {
	var wg sync.WaitGroup
	var mu sync.Mutex

	if s.store != nil {
		subs := s.store.List()
		for _, sub := range subs {
			wg.Add(1)
			go func(sub Subscription) {
				defer wg.Done()
				err := s.sendFn(ctx, s.client, s.vapid, sub, note)
				if err == nil {
					mu.Lock()
					sent++
					mu.Unlock()
					return
				}
				if errors.Is(err, ErrSubscriptionGone) {
					_ = s.store.Remove(sub.Endpoint)
					return
				}
				mu.Lock()
				lastErr = err
				mu.Unlock()
				log.Printf("[webpush] send to %s failed: %v", sub.Label, err)
			}(sub)
		}
	}

	if s.apns != nil && s.apns.Configured() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			apnsSent, apnsErr := s.apns.Broadcast(ctx, note)
			mu.Lock()
			sent += apnsSent
			if apnsErr != nil {
				lastErr = apnsErr
			}
			mu.Unlock()
		}()
	}

	if s.fcm != nil && s.fcm.Configured() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fcmSent, fcmErr := s.fcm.Broadcast(ctx, note)
			mu.Lock()
			sent += fcmSent
			if fcmErr != nil {
				lastErr = fcmErr
			}
			mu.Unlock()
		}()
	}

	wg.Wait()
	return sent, lastErr
}

// SendToEndpoint delivers note to a single subscribed endpoint.
func (s *Sender) SendToEndpoint(ctx context.Context, endpoint string, note Notification) error {
	sub, ok := s.store.Get(endpoint)
	if !ok {
		return errors.New("当前设备尚未开启推送")
	}
	err := s.sendFn(ctx, s.client, s.vapid, sub, note)
	if errors.Is(err, ErrSubscriptionGone) {
		_ = s.store.Remove(sub.Endpoint)
		return errors.New("当前设备的推送订阅已过期，请重新开启")
	}
	return err
}

const maxStreamFrameBytes = 32 << 20

// Watcher subscribes to the language_server's real-time
// JetboxSubscribeToSummaries Connect-JSON stream and mirrors Antigravity's
// official notification state machine (Ho/Do/Cab/Dab/Gab):
//   - Only top-level, visible user conversations emit completion notifications,
//     and ONLY when notFullyIdle transitions from true -> false (so subagent
//     rounds never cause false "finished" pushes).
//   - Subagent/CLI/internal/USER_CANCELED completions are suppressed.
//   - Active waitingSteps (terminal command, URL, question, permission) emit
//     deduplicated action notifications deep-linked to /c/<cascadeId>.
type cachedCascadeMeta struct {
	title     string
	stepCount int
}

type Watcher struct {
	instance     *lsproc.Instance
	sender       *Sender
	pollInterval time.Duration
	streamClient *http.Client

	seeded          bool
	active          map[string]bool
	meta            map[string]cachedCascadeMeta
	subagentWaiting map[string]string // parent cascadeID -> active waiting action from child subagent
	notifiedWaiting map[string]time.Time
}

// NewWatcher creates a real-time conversation event watcher.
func NewWatcher(instance *lsproc.Instance, sender *Sender, pollInterval time.Duration) *Watcher {
	if pollInterval <= 0 {
		pollInterval = 3 * time.Second
	}
	return &Watcher{
		instance:     instance,
		sender:       sender,
		pollInterval: pollInterval,
		streamClient: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
		active:          make(map[string]bool),
		meta:            make(map[string]cachedCascadeMeta),
		subagentWaiting: make(map[string]string),
		notifiedWaiting: make(map[string]time.Time),
	}
}

// Run maintains the JetboxSubscribeToSummaries stream while at least one device
// is subscribed, reconnecting with backoff if the stream drops.
func (w *Watcher) Run(ctx context.Context) {
	if w.instance == nil || w.sender == nil {
		return
	}

	for {
		if ctx.Err() != nil {
			return
		}
		if w.sender.SubscriberCount() == 0 {
			w.resetState()
			select {
			case <-ctx.Done():
				return
			case <-time.After(w.pollInterval):
			}
			continue
		}

		// Run stream until disconnected or subscriptions drop to zero.
		streamCtx, cancelStream := context.WithCancel(ctx)
		go func() {
			t := time.NewTicker(w.pollInterval)
			defer t.Stop()
			for {
				select {
				case <-streamCtx.Done():
					return
				case <-t.C:
					if w.sender.SubscriberCount() == 0 {
						cancelStream()
						return
					}
				}
			}
		}()

		err := w.consumeSummaryStream(streamCtx)
		cancelStream()
		if ctx.Err() != nil {
			return
		}
		if err != nil && w.sender.SubscriberCount() > 0 {
			log.Printf("[webpush] summary stream disconnected (%v), reconnecting…", err)
		}
		w.resetState()
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.pollInterval):
		}
	}
}

func (w *Watcher) resetState() {
	w.seeded = false
	clear(w.active)
	clear(w.meta)
	clear(w.subagentWaiting)
}

type summaryStreamFrame struct {
	Updates map[string]trajectorySummary `json:"updates"`
	Deletes []string                     `json:"deletes"`
}

type trajectorySummary struct {
	TrajectoryID                    string        `json:"trajectoryId"`
	Status                          string        `json:"status"`
	Source                          string        `json:"source"`
	TrajectoryType                  string        `json:"trajectoryType"`
	Summary                         string        `json:"summary"`
	StepCount                       int           `json:"stepCount"`
	NotFullyIdle                    bool          `json:"notFullyIdle"`
	HasActiveChildren               bool          `json:"hasActiveChildren"`
	LatestExecutorTerminationReason string        `json:"latestExecutorTerminationReason"`
	WaitingSteps                    []waitingStep `json:"waitingSteps"`
	LatestTaskBoundaryStep          *struct {
		TaskBoundary *struct {
			TaskName   string `json:"taskName"`
			TaskStatus string `json:"taskStatus"`
		} `json:"taskBoundary"`
	} `json:"latestTaskBoundaryStep"`
	Annotations struct {
		Title string `json:"title"`
	} `json:"annotations"`
	TrajectoryMetadata struct {
		ParentConversationID string          `json:"parentConversationId"`
		RootConversationID   string          `json:"rootConversationId"`
		NestingDepth         int             `json:"nestingDepth"`
		IsBattleModeFork     bool            `json:"isBattleModeFork"`
		SubagentSpec         json.RawMessage `json:"subagentSpec"`
		SourceMetadata       *struct {
			HideFromConversationList bool `json:"hideFromConversationList"`
		} `json:"sourceMetadata"`
	} `json:"trajectoryMetadata"`
}

type waitingStep struct {
	StepIndex int            `json:"stepIndex"`
	Step      trajectoryStep `json:"step"`
}

type trajectoryStep struct {
	Type     string `json:"type"`
	Status   string `json:"status"`
	Metadata struct {
		SourceTrajectoryStepInfo struct {
			CascadeID string `json:"cascadeId"`
		} `json:"sourceTrajectoryStepInfo"`
	} `json:"metadata"`
	RunCommand *struct {
		CommandLine string `json:"commandLine"`
	} `json:"runCommand"`
	OpenBrowserURL *struct {
		URL string `json:"url"`
	} `json:"openBrowserUrl"`
	AskQuestion *struct {
		Questions []struct {
			Question string `json:"question"`
		} `json:"questions"`
	} `json:"askQuestion"`
	RequestedInteraction *struct {
		Permission *struct {
			Resource *struct {
				Target string `json:"target"`
			} `json:"resource"`
		} `json:"permission"`
		RunCommand *struct {
			CommandLine string `json:"commandLine"`
		} `json:"runCommand"`
	} `json:"requestedInteraction"`
}

func (w *Watcher) consumeSummaryStream(ctx context.Context) error {
	// Connect server-streaming envelope: 1 byte flags (0) + 4 bytes length BE + "{}"
	payload := []byte("{}")
	var reqBody bytes.Buffer
	reqBody.WriteByte(0x00)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
	reqBody.Write(lenBuf[:])
	reqBody.Write(payload)

	endpoint := fmt.Sprintf("%s/exa.language_server_pb.LanguageServerService/JetboxSubscribeToSummaries", w.instance.BaseURL())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if w.instance.CSRFToken != "" {
		req.Header.Set(lsproc.CSRFHeader, w.instance.CSRFToken)
	}

	resp, err := w.streamClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JetboxSubscribeToSummaries returned %s", resp.Status)
	}

	var hdr [5]byte
	for {
		if _, err := io.ReadFull(resp.Body, hdr[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		flags := hdr[0]
		frameLen := binary.BigEndian.Uint32(hdr[1:5])
		if frameLen > maxStreamFrameBytes {
			return fmt.Errorf("stream frame too large (%d bytes)", frameLen)
		}
		buf := make([]byte, frameLen)
		if _, err := io.ReadFull(resp.Body, buf); err != nil {
			return err
		}
		// Bit 1 (0x02) marks the Connect end-of-stream trailer frame.
		if flags&0x02 != 0 {
			return nil
		}
		var frame summaryStreamFrame
		if err := json.Unmarshal(buf, &frame); err != nil {
			continue
		}
		w.processFrame(ctx, &frame)
	}
}

// isNotifiableSource mirrors official Ho(source): only interactive Antigravity
// UI conversations notify; CLI/internal/eval trajectories are ignored.
func isNotifiableSource(source string) bool {
	switch source {
	case "", "CORTEX_TRAJECTORY_SOURCE_UNSPECIFIED", "CORTEX_TRAJECTORY_SOURCE_JETBOX", "CORTEX_TRAJECTORY_SOURCE_CIDER":
		return true
	default:
		return false
	}
}

// isHiddenConversation mirrors official Do(summary).
func isHiddenConversation(s trajectorySummary) bool {
	return s.TrajectoryMetadata.SourceMetadata != nil && s.TrajectoryMetadata.SourceMetadata.HideFromConversationList
}

// isSubagentOrInternal reports whether summary belongs to a child subagent,
// battle-mode fork, side question (/btw), or commit-message helper rather than
// a top-level user conversation.
func isSubagentOrInternal(id string, s trajectorySummary) bool {
	tm := s.TrajectoryMetadata
	if strings.TrimSpace(tm.ParentConversationID) != "" {
		return true
	}
	if tm.NestingDepth > 0 || tm.IsBattleModeFork {
		return true
	}
	if len(tm.SubagentSpec) > 0 && string(tm.SubagentSpec) != "null" && string(tm.SubagentSpec) != "{}" {
		return true
	}
	if root := strings.TrimSpace(tm.RootConversationID); root != "" && root != id {
		return true
	}
	if s.TrajectoryType != "" && s.TrajectoryType != "CORTEX_TRAJECTORY_TYPE_CASCADE" {
		return true
	}
	return false
}

func summaryMayHaveWaiting(s trajectorySummary) bool {
	return s.Status == "CASCADE_RUN_STATUS_RUNNING" ||
		s.Status == "CASCADE_RUN_STATUS_BUSY" ||
		s.HasActiveChildren
}

func (w *Watcher) processFrame(ctx context.Context, frame *summaryStreamFrame) {
	if frame == nil {
		return
	}
	now := time.Now()

	// Initial snapshot frame: seed active & existing waiting steps without firing
	// alert notifications, while reconciling any stale Live Activity cards left
	// over from before a server restart or stream reconnect.
	if !w.seeded {
		for id, s := range frame.Updates {
			if !isNotifiableSource(s.Source) || isHiddenConversation(s) {
				continue
			}
			if !isSubagentOrInternal(id, s) {
				convTitle := compactTitle(s.Annotations.Title)
				if convTitle == "" {
					convTitle = compactTitle(s.Summary)
				}
				w.meta[id] = cachedCascadeMeta{title: convTitle, stepCount: s.StepCount}
				if s.NotFullyIdle {
					w.active[id] = true
					hasPending := summaryMayHaveWaiting(s) && len(s.WaitingSteps) > 0
					laStatus := "RUNNING"
					laAction := formatLiveActivityAction(s)
					if hasPending {
						laStatus = "WAITING_APPROVAL"
						laAction = formatWaitingLiveActivityAction(s.WaitingSteps[0].Step)
					}
					w.syncLiveActivityAsync(ctx, id, convTitle, laStatus, s.StepCount, laAction, hasPending)
				}
			}
			trajID := s.TrajectoryID
			if trajID == "" {
				trajID = id
			}
			for _, ws := range s.WaitingSteps {
				w.notifiedWaiting[fmt.Sprintf("%s-%d", trajID, ws.StepIndex)] = now
			}
		}
		if la := w.sender.LiveActivity(); la != nil && la.Active() && la.Store() != nil {
			for _, trackedID := range la.Store().ListTrackedCascades() {
				if !w.active[trackedID] {
					m := w.meta[trackedID]
					w.endLiveActivityImmediateAsync(ctx, trackedID, m.title, "COMPLETED", m.stepCount)
				}
			}
		}
		w.seeded = true
		return
	}

	// Prune old waiting dedup entries (> 6 hours).
	for k, ts := range w.notifiedWaiting {
		if now.Sub(ts) > 6*time.Hour {
			delete(w.notifiedWaiting, k)
		}
	}

	for _, id := range frame.Deletes {
		wasActive := w.active[id]
		m := w.meta[id]
		delete(w.active, id)
		delete(w.meta, id)
		if wasActive {
			w.endLiveActivityImmediateAsync(ctx, id, m.title, "COMPLETED", m.stepCount)
		}
	}

	for id, s := range frame.Updates {
		if !isNotifiableSource(s.Source) {
			delete(w.active, id)
			continue
		}
		hidden := isHiddenConversation(s)
		subagent := isSubagentOrInternal(id, s)

		// 1. Completion transition (official Dab/n) & Live Activity status sync:
		// Strictly top-level, visible user conversations only; uses notFullyIdle
		// so subagent activity never triggers spurious completions.
		if !hidden && !subagent {
			convTitle := compactTitle(s.Annotations.Title)
			if convTitle == "" {
				convTitle = compactTitle(s.Summary)
			}
			w.meta[id] = cachedCascadeMeta{title: convTitle, stepCount: s.StepCount}

			if s.NotFullyIdle {
				w.active[id] = true
				hasPending := summaryMayHaveWaiting(s) && len(s.WaitingSteps) > 0
				laStatus := "RUNNING"
				laAction := formatLiveActivityAction(s)
				if hasPending {
					laStatus = "WAITING_APPROVAL"
					laAction = formatWaitingLiveActivityAction(s.WaitingSteps[0].Step)
				} else if subAction, ok := w.subagentWaiting[id]; ok && s.HasActiveChildren {
					// Preserve child subagent's pending approval state on the parent card until resolved.
					hasPending = true
					laStatus = "WAITING_APPROVAL"
					laAction = subAction
				} else {
					delete(w.subagentWaiting, id)
				}
				w.syncLiveActivityAsync(ctx, id, convTitle, laStatus, s.StepCount, laAction, hasPending)
			} else if w.active[id] {
				delete(w.active, id)
				delete(w.subagentWaiting, id)
				finalStatus := "COMPLETED"
				canceled := isUserCanceled(s.LatestExecutorTerminationReason)
				if canceled {
					finalStatus = "CANCELLED"
				} else if s.Status == "CASCADE_RUN_STATUS_FAILED" || s.Status == "CASCADE_RUN_STATUS_ERROR" {
					finalStatus = "FAILED"
				}
				w.finishConversationAsync(ctx, id, convTitle, finalStatus, s.StepCount, canceled)
			}
		} else {
			delete(w.active, id)
		}

		// Clear tracked subagent approval on parent once this subagent no longer has waiting steps.
		if subagent && (!summaryMayHaveWaiting(s) || len(s.WaitingSteps) == 0) {
			parentID := strings.TrimSpace(s.TrajectoryMetadata.RootConversationID)
			if parentID == "" {
				parentID = strings.TrimSpace(s.TrajectoryMetadata.ParentConversationID)
			}
			if parentID != "" {
				delete(w.subagentWaiting, parentID)
			}
		}

		// 2. Waiting / permission prompts (official Cab/m):
		// Fires for top-level conversations or subagents requesting explicit user approval.
		if !summaryMayHaveWaiting(s) || len(s.WaitingSteps) == 0 {
			continue
		}
		if hidden && !subagent {
			continue
		}
		trajID := s.TrajectoryID
		if trajID == "" {
			trajID = id
		}
		for _, ws := range s.WaitingSteps {
			key := fmt.Sprintf("%s-%d", trajID, ws.StepIndex)
			if _, seen := w.notifiedWaiting[key]; seen {
				continue
			}
			w.notifiedWaiting[key] = now

			targetID := id
			if srcID := strings.TrimSpace(ws.Step.Metadata.SourceTrajectoryStepInfo.CascadeID); srcID != "" {
				targetID = srcID
			} else if subagent {
				if rootID := strings.TrimSpace(s.TrajectoryMetadata.RootConversationID); rootID != "" {
					targetID = rootID
				} else if parentID := strings.TrimSpace(s.TrajectoryMetadata.ParentConversationID); parentID != "" {
					targetID = parentID
				}
			}
			if subagent && targetID != id {
				// Preserve parent conversation's title & step count instead of overwriting with subagent metadata.
				pm := w.meta[targetID]
				parentTitle := pm.title
				parentSteps := pm.stepCount
				if parentSteps < 1 {
					parentSteps = s.StepCount
				}
				waitAction := formatWaitingLiveActivityAction(ws.Step)
				w.subagentWaiting[targetID] = waitAction
				w.syncLiveActivityAsync(ctx, targetID, parentTitle, "WAITING_APPROVAL", parentSteps, waitAction, true)
			}
			title, body := formatWaitingNotification(ws.Step)
			w.notifyAsync(ctx, Notification{
				Title:             title,
				Body:              body,
				URL:               conversationURL(targetID),
				CascadeID:         targetID,
				Tag:               fmt.Sprintf("%d%s", ws.StepIndex, targetID),
				InterruptionLevel: "time-sensitive",
				Status:            "WAITING_APPROVAL",
			})
		}
	}
}

// formatWaitingNotification builds concise Chinese push alerts for interactive waiting steps.
func formatWaitingNotification(st trajectoryStep) (title, body string) {
	if st.RunCommand != nil && strings.TrimSpace(st.RunCommand.CommandLine) != "" {
		return "⚠️ 需要确认终端命令", sanitizePushText(compactLine(st.RunCommand.CommandLine, 120))
	}
	if st.RequestedInteraction != nil && st.RequestedInteraction.RunCommand != nil && strings.TrimSpace(st.RequestedInteraction.RunCommand.CommandLine) != "" {
		return "⚠️ 需要确认终端命令", sanitizePushText(compactLine(st.RequestedInteraction.RunCommand.CommandLine, 120))
	}
	if st.OpenBrowserURL != nil && strings.TrimSpace(st.OpenBrowserURL.URL) != "" {
		return "⚠️ 需要确认打开网址", sanitizePushText(compactLine(st.OpenBrowserURL.URL, 120))
	}
	if st.AskQuestion != nil {
		if len(st.AskQuestion.Questions) > 0 && strings.TrimSpace(st.AskQuestion.Questions[0].Question) != "" {
			return "💬 Agent 有问题等你回答", sanitizePushText(compactLine(st.AskQuestion.Questions[0].Question, 120))
		}
		return "💬 Agent 有问题等你回答", "轻点进入对话回复问题"
	}
	if st.RequestedInteraction != nil && st.RequestedInteraction.Permission != nil && st.RequestedInteraction.Permission.Resource != nil && strings.TrimSpace(st.RequestedInteraction.Permission.Resource.Target) != "" {
		return "⚠️ 需要确认权限", sanitizePushText(compactLine(st.RequestedInteraction.Permission.Resource.Target, 120))
	}
	if strings.Contains(st.Type, "RUN_COMMAND") {
		return "⚠️ 需要确认终端命令", "Agent 正在等待你确认后继续执行"
	}
	if strings.Contains(st.Type, "ASK") {
		return "💬 Agent 有问题等你回答", "轻点进入对话回复问题"
	}
	return "⚠️ 需要你确认操作", "Agent 正在等待你的反馈"
}

func isUserCanceled(reason string) bool {
	return strings.Contains(strings.ToUpper(reason), "USER_CANCELED")
}

func conversationURL(cascadeID string) string {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return "/"
	}
	return "/c/" + cascadeID
}

func (w *Watcher) notifyAsync(ctx context.Context, note Notification) {
	go func() {
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_, _ = w.sender.Broadcast(sendCtx, note)
	}()
}

// pushFCMStatusAsync mirrors Live Activity state to Android's ongoing status
// notification (throttled inside FCMSender.PushStatus).
func (w *Watcher) pushFCMStatusAsync(ctx context.Context, u FCMStatusUpdate) {
	fcm := w.sender.FCM()
	if fcm == nil || !fcm.Configured() || fcm.Store() == nil || fcm.Store().Count() == 0 {
		return
	}
	go func() {
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_, _ = fcm.PushStatus(sendCtx, u)
	}()
}

func (w *Watcher) syncLiveActivityAsync(ctx context.Context, cascadeID, title, status string, stepCount int, latestAction string, hasPending bool) {
	w.pushFCMStatusAsync(ctx, FCMStatusUpdate{
		CascadeID:         cascadeID,
		ConversationTitle: title,
		Status:            status,
		StepCount:         stepCount,
		LatestAction:      latestAction,
		HasPendingAction:  hasPending,
	})
	la := w.sender.LiveActivity()
	if la == nil || !la.Active() {
		return
	}
	la.EnqueueSync(cascadeID, func(runCtx context.Context) {
		action := latestAction
		var runningCount int
		var taskTitle, taskCmd string
		var startedAt time.Time

		// Fetch trailing steps from the local language_server so the Lock Screen /
		// Dynamic Island shows real focus, plan progress, or running commands.
		if !hasPending && w.instance != nil {
			detail := w.fetchLiveActivityDetail(runCtx, cascadeID, stepCount)
			runningCount = detail.RunningTaskCount
			taskTitle = detail.ActiveTaskTitle
			taskCmd = detail.ActiveTaskCommand
			startedAt = detail.StartedAt
			if detail.LatestAction != "" {
				action = detail.LatestAction
			}
		}
		la.SyncDetailedState(runCtx, cascadeID, title, status, stepCount, action, hasPending, runningCount, taskTitle, taskCmd, startedAt)
	})
}

func (w *Watcher) endLiveActivityImmediateAsync(ctx context.Context, cascadeID, title, finalStatus string, stepCount int) {
	w.pushFCMStatusAsync(ctx, FCMStatusUpdate{
		CascadeID:         cascadeID,
		ConversationTitle: title,
		Status:            finalStatus,
		StepCount:         stepCount,
	})
	la := w.sender.LiveActivity()
	if la == nil || !la.Active() {
		return
	}
	go func() {
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		la.EndSessionImmediate(sendCtx, cascadeID, title, finalStatus, stepCount)
	}()
}

// finishConversationAsync fetches the final reply summary (when available),
// updates the Lock Screen Live Activity to its completed/failed/cancelled state
// (retained on Lock Screen for 10 min while Dynamic Island collapses immediately),
// and sends the persistent Chinese completion/error alert notification.
func (w *Watcher) finishConversationAsync(ctx context.Context, cascadeID, convTitle, finalStatus string, stepCount int, canceled bool) {
	go func() {
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()

		var finalSummary string
		if !canceled && w.instance != nil {
			detail := w.fetchLiveActivityDetail(sendCtx, cascadeID, stepCount)
			finalSummary = detail.FinalReplySummary
		}

		if fcm := w.sender.FCM(); fcm != nil && fcm.Configured() {
			fcmStatus := finalStatus
			if canceled {
				fcmStatus = "CANCELLED"
			}
			_, _ = fcm.PushStatus(sendCtx, FCMStatusUpdate{
				CascadeID:         cascadeID,
				ConversationTitle: convTitle,
				Status:            fcmStatus,
				StepCount:         stepCount,
				LatestAction:      finalSummary,
			})
		}

		if la := w.sender.LiveActivity(); la != nil && la.Active() {
			retention := liveActivityEndRetention
			if canceled {
				retention = 30 * time.Second
			}
			la.EndSessionWithSummary(sendCtx, cascadeID, convTitle, finalStatus, stepCount, finalSummary, retention)
		}

		if canceled {
			return
		}

		noteTitle := "✅ 任务已完成"
		lvl := "active"
		if finalStatus == "FAILED" {
			noteTitle = "❌ 任务执行出错"
			lvl = "time-sensitive"
		}

		var body string
		prefix := ""
		if convTitle != "" {
			prefix = "「" + convTitle + "」"
		}
		if finalStatus == "FAILED" {
			if finalSummary != "" {
				body = prefix + finalSummary
			} else if prefix != "" {
				body = prefix + "执行遇到错误，轻点查看详情"
			} else {
				body = "执行遇到错误，轻点查看详情"
			}
		} else {
			if finalSummary != "" {
				body = prefix + finalSummary
			} else if stepCount > 0 {
				body = fmt.Sprintf("%s已执行完毕（共 %d 步），轻点查看结果", prefix, stepCount)
			} else {
				body = prefix + "已执行完毕，轻点查看结果"
			}
		}

		plainBody := strings.NewReplacer("`", "", "**", "", "~~", "").Replace(body)
		_, _ = w.sender.Broadcast(sendCtx, Notification{
			Title:             noteTitle,
			Body:              compactLine(sanitizePushText(plainBody), 160),
			URL:               conversationURL(cascadeID),
			CascadeID:         cascadeID,
			Tag:               fmt.Sprintf("agent-finished-%s-%d", cascadeID, stepCount),
			InterruptionLevel: lvl,
			Status:            finalStatus,
		})
	}()
}

func formatLiveActivityAction(s trajectorySummary) string {
	if s.LatestTaskBoundaryStep != nil && s.LatestTaskBoundaryStep.TaskBoundary != nil {
		if st := compactLine(s.LatestTaskBoundaryStep.TaskBoundary.TaskStatus, 90); st != "" {
			return st
		}
		if name := compactLine(s.LatestTaskBoundaryStep.TaskBoundary.TaskName, 90); name != "" {
			return name
		}
	}
	if s.HasActiveChildren {
		return "子任务协同分析处理中…"
	}
	return "Agent 正在分析并处理任务…"
}

func formatWaitingLiveActivityAction(st trajectoryStep) string {
	if st.RunCommand != nil && strings.TrimSpace(st.RunCommand.CommandLine) != "" {
		return "待确认命令: " + compactLine(st.RunCommand.CommandLine, 80)
	}
	if st.RequestedInteraction != nil && st.RequestedInteraction.RunCommand != nil && strings.TrimSpace(st.RequestedInteraction.RunCommand.CommandLine) != "" {
		return "待确认命令: " + compactLine(st.RequestedInteraction.RunCommand.CommandLine, 80)
	}
	if st.OpenBrowserURL != nil && strings.TrimSpace(st.OpenBrowserURL.URL) != "" {
		return "待确认打开网址: " + compactLine(st.OpenBrowserURL.URL, 72)
	}
	if st.AskQuestion != nil {
		if len(st.AskQuestion.Questions) > 0 && strings.TrimSpace(st.AskQuestion.Questions[0].Question) != "" {
			return "等待回答: " + compactLine(st.AskQuestion.Questions[0].Question, 80)
		}
		return "Agent 有问题需要你回答"
	}
	if st.RequestedInteraction != nil && st.RequestedInteraction.Permission != nil && st.RequestedInteraction.Permission.Resource != nil && strings.TrimSpace(st.RequestedInteraction.Permission.Resource.Target) != "" {
		return "待确认权限: " + compactLine(st.RequestedInteraction.Permission.Resource.Target, 80)
	}
	return "需要你确认后继续执行"
}

func compactTitle(raw string) string {
	return compactLine(raw, 60)
}

func compactLine(raw string, maxRunes int) string {
	t := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if t == "" {
		return ""
	}
	r := []rune(t)
	if len(r) > maxRunes {
		return string(r[:maxRunes]) + "…"
	}
	return t
}
