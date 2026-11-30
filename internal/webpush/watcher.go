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
	vapid   *VAPIDKeys
	store   *Store
	apns    *APNSSender
	subject string
	client  *http.Client
	sendFn  func(ctx context.Context, client *http.Client, vapid *VAPIDKeys, sub Subscription, note Notification) error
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

// SubscriberCount returns the total number of active push targets (Web Push +
// native iOS APNs when configured).
func (s *Sender) SubscriberCount() int {
	n := 0
	if s.store != nil {
		n += s.store.Count()
	}
	if s.apns != nil && s.apns.Configured() && s.apns.Store() != nil {
		n += s.apns.Store().Count()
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
type Watcher struct {
	instance     *lsproc.Instance
	sender       *Sender
	pollInterval time.Duration
	streamClient *http.Client

	seeded          bool
	active          map[string]bool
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
	Annotations                     struct {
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

	// Initial snapshot frame: seed active & existing waiting steps without firing notifications.
	if !w.seeded {
		for id, s := range frame.Updates {
			if !isNotifiableSource(s.Source) || isHiddenConversation(s) {
				continue
			}
			if !isSubagentOrInternal(id, s) && s.NotFullyIdle {
				w.active[id] = true
			}
			trajID := s.TrajectoryID
			if trajID == "" {
				trajID = id
			}
			for _, ws := range s.WaitingSteps {
				w.notifiedWaiting[fmt.Sprintf("%s-%d", trajID, ws.StepIndex)] = now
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
		delete(w.active, id)
	}

	for id, s := range frame.Updates {
		if !isNotifiableSource(s.Source) {
			delete(w.active, id)
			continue
		}
		hidden := isHiddenConversation(s)
		subagent := isSubagentOrInternal(id, s)

		// 1. Completion transition (official Dab/n):
		// Strictly top-level, visible user conversations only; uses notFullyIdle
		// so subagent activity never triggers spurious completions.
		if !hidden && !subagent {
			if s.NotFullyIdle {
				w.active[id] = true
			} else if w.active[id] {
				delete(w.active, id)
				if !isUserCanceled(s.LatestExecutorTerminationReason) {
					title := compactTitle(s.Annotations.Title)
					if title == "" {
						title = compactTitle(s.Summary)
					}
					body := "Agent finished"
					if title != "" {
						body = "Agent finished: " + title
					}
					if s.Status == "CASCADE_RUN_STATUS_FAILED" || s.Status == "CASCADE_RUN_STATUS_ERROR" {
						body = "Agent failed"
						if title != "" {
							body = "Agent failed: " + title
						}
					}
					w.notifyAsync(ctx, Notification{
						Title:     "Antigravity",
						Body:      body,
						URL:       conversationURL(id),
						CascadeID: id,
						Tag:       fmt.Sprintf("agent-finished-%s-%d", id, s.StepCount),
					})
				}
			}
		} else {
			delete(w.active, id)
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
			title, body := formatWaitingNotification(ws.Step)
			w.notifyAsync(ctx, Notification{
				Title:     title,
				Body:      body,
				URL:       conversationURL(targetID),
				CascadeID: targetID,
				Tag:       fmt.Sprintf("%d%s", ws.StepIndex, targetID),
			})
		}
	}
}

// formatWaitingNotification mirrors Antigravity's official Gab() notification
// wording for each interactive waiting step type.
func formatWaitingNotification(st trajectoryStep) (title, body string) {
	if st.RunCommand != nil && strings.TrimSpace(st.RunCommand.CommandLine) != "" {
		return "Requesting your permission in Terminal:", "Command: " + compactLine(st.RunCommand.CommandLine, 140)
	}
	if st.RequestedInteraction != nil && st.RequestedInteraction.RunCommand != nil && strings.TrimSpace(st.RequestedInteraction.RunCommand.CommandLine) != "" {
		return "Requesting your permission in Terminal:", "Command: " + compactLine(st.RequestedInteraction.RunCommand.CommandLine, 140)
	}
	if st.OpenBrowserURL != nil && strings.TrimSpace(st.OpenBrowserURL.URL) != "" {
		return "Requesting your permission to open URL:", "URL: " + compactLine(st.OpenBrowserURL.URL, 140)
	}
	if st.AskQuestion != nil {
		n := len(st.AskQuestion.Questions)
		if n > 1 {
			title = "The agent has questions for you:"
		} else {
			title = "The agent has a question for you:"
		}
		if n > 0 && strings.TrimSpace(st.AskQuestion.Questions[0].Question) != "" {
			body = compactLine(st.AskQuestion.Questions[0].Question, 140)
		} else if n > 1 {
			body = "Click to respond to the questions."
		} else {
			body = "Click to respond to the question."
		}
		return title, body
	}
	if st.RequestedInteraction != nil && st.RequestedInteraction.Permission != nil && st.RequestedInteraction.Permission.Resource != nil && strings.TrimSpace(st.RequestedInteraction.Permission.Resource.Target) != "" {
		return "Requesting your permission:", compactLine(st.RequestedInteraction.Permission.Resource.Target, 140)
	}
	if strings.Contains(st.Type, "RUN_COMMAND") {
		return "Requesting your permission in Terminal:", "The agent is waiting for your approval."
	}
	if strings.Contains(st.Type, "ASK") {
		return "The agent has a question for you:", "Click to respond to the question."
	}
	return "Action requires your attention", "The agent is waiting for your input."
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
