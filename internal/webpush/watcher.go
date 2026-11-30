package webpush

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// Broadcast sends note to all subscribed devices. Returns how many succeeded
// and the last error if all failed.
func (s *Sender) Broadcast(ctx context.Context, note Notification) (sent int, lastErr error) {
	subs := s.store.List()
	if len(subs) == 0 {
		return 0, nil
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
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

// Watcher polls the connected language_server for conversation state
// transitions aligned with Antigravity's official OS notification logic
// (waitingSteps action prompts + notFullyIdle completion transitions) and
// broadcasts Web Push notifications when at least one device is subscribed.
type Watcher struct {
	instance     *lsproc.Instance
	sender       *Sender
	pollInterval time.Duration

	seeded          bool
	active          map[string]bool
	lastStepChecked map[string]int
	notifiedWaiting map[string]time.Time
}

// NewWatcher creates a conversation event watcher.
func NewWatcher(instance *lsproc.Instance, sender *Sender, pollInterval time.Duration) *Watcher {
	if pollInterval <= 0 {
		pollInterval = 3 * time.Second
	}
	return &Watcher{
		instance:        instance,
		sender:          sender,
		pollInterval:    pollInterval,
		active:          make(map[string]bool),
		lastStepChecked: make(map[string]int),
		notifiedWaiting: make(map[string]time.Time),
	}
}

// Run polls until ctx is cancelled. When no devices are subscribed, it idles
// without calling the language server.
func (w *Watcher) Run(ctx context.Context) {
	if w.instance == nil || w.sender == nil {
		return
	}
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if w.sender.store.Count() == 0 {
				w.seeded = false
				continue
			}
			w.pollOnce(ctx)
		}
	}
}

type trajectoriesResp struct {
	TrajectorySummaries map[string]trajectorySummary `json:"trajectorySummaries"`
}

type trajectorySummary struct {
	TrajectoryID                    string        `json:"trajectoryId"`
	Status                          string        `json:"status"`
	Summary                         string        `json:"summary"`
	StepCount                       int           `json:"stepCount"`
	NotFullyIdle                    *bool         `json:"notFullyIdle"`
	HasActiveChildren               bool          `json:"hasActiveChildren"`
	LatestExecutorTerminationReason string        `json:"latestExecutorTerminationReason"`
	WaitingSteps                    []waitingStep `json:"waitingSteps"`
	TrajectoryMetadata              struct {
		ParentConversationID string `json:"parentConversationId"`
	} `json:"trajectoryMetadata"`
}

type waitingStep struct {
	StepIndex int            `json:"stepIndex"`
	Step      trajectoryStep `json:"step"`
}

type trajectoryStepsResp struct {
	Steps []trajectoryStep `json:"steps"`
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

func summaryIsActive(s trajectorySummary) bool {
	if s.NotFullyIdle != nil {
		return *s.NotFullyIdle
	}
	return s.Status == "CASCADE_RUN_STATUS_RUNNING" || s.Status == "CASCADE_RUN_STATUS_BUSY"
}

func summaryMayHaveWaiting(s trajectorySummary) bool {
	return s.Status == "CASCADE_RUN_STATUS_RUNNING" ||
		s.Status == "CASCADE_RUN_STATUS_BUSY" ||
		s.HasActiveChildren ||
		(s.NotFullyIdle != nil && *s.NotFullyIdle)
}

func (w *Watcher) pollOnce(ctx context.Context) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	raw, err := w.instance.Call(callCtx, "GetAllCascadeTrajectories", nil)
	cancel()
	if err != nil {
		return
	}

	var parsed trajectoriesResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return
	}

	now := time.Now()
	if !w.seeded {
		for id, s := range parsed.TrajectorySummaries {
			if summaryIsActive(s) {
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

	// Drop deleted conversations from active tracking (matching official Dab).
	for id := range w.active {
		if _, exists := parsed.TrajectorySummaries[id]; !exists {
			delete(w.active, id)
			delete(w.lastStepChecked, id)
		}
	}

	for id, s := range parsed.TrajectorySummaries {
		isSubagent := strings.TrimSpace(s.TrajectoryMetadata.ParentConversationID) != ""
		isActive := summaryIsActive(s)

		// 1. Completion transition (official Dab/n): active -> idle, non-subagent, not USER_CANCELED.
		if isActive {
			w.active[id] = true
		} else if w.active[id] {
			delete(w.active, id)
			delete(w.lastStepChecked, id)
			if !isSubagent && !isUserCanceled(s.LatestExecutorTerminationReason) {
				title := compactTitle(s.Summary)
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

		// 2. Waiting / permission prompts (official Cab/m): check both top-level and subagents.
		if !summaryMayHaveWaiting(s) {
			continue
		}
		trajID := s.TrajectoryID
		if trajID == "" {
			trajID = id
		}
		if len(s.WaitingSteps) > 0 {
			for _, ws := range s.WaitingSteps {
				key := fmt.Sprintf("%s-%d", trajID, ws.StepIndex)
				if _, seen := w.notifiedWaiting[key]; seen {
					continue
				}
				w.notifiedWaiting[key] = now
				targetID := id
				if srcID := strings.TrimSpace(ws.Step.Metadata.SourceTrajectoryStepInfo.CascadeID); srcID != "" {
					targetID = srcID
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
			continue
		}

		// Fallback when upstream summary omits waitingSteps: inspect steps on stepCount change.
		if !isSubagent && s.Status == "CASCADE_RUN_STATUS_RUNNING" && s.StepCount != w.lastStepChecked[id] {
			w.lastStepChecked[id] = s.StepCount
			w.checkWaitingApprovalFallback(ctx, id, trajID)
		}
	}
}

func (w *Watcher) checkWaitingApprovalFallback(ctx context.Context, cascadeID, trajID string) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	raw, err := w.instance.Call(callCtx, "GetCascadeTrajectorySteps", map[string]any{
		"cascadeId": cascadeID,
	})
	cancel()
	if err != nil {
		return
	}
	var parsed trajectoryStepsResp
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Steps) == 0 {
		return
	}

	start := len(parsed.Steps) - 10
	if start < 0 {
		start = 0
	}
	for i := len(parsed.Steps) - 1; i >= start; i-- {
		st := parsed.Steps[i]
		if st.Status != "CORTEX_STEP_STATUS_WAITING" {
			continue
		}
		if st.RequestedInteraction == nil && st.RunCommand == nil && st.OpenBrowserURL == nil && st.AskQuestion == nil {
			if !strings.Contains(st.Type, "RUN_COMMAND") && !strings.Contains(st.Type, "ASK") && !strings.Contains(st.Type, "NOTIFY_USER") {
				continue
			}
		}
		dedupKey := fmt.Sprintf("%s-%d", trajID, i)
		if _, already := w.notifiedWaiting[dedupKey]; already {
			return
		}
		w.notifiedWaiting[dedupKey] = time.Now()
		targetID := cascadeID
		if srcID := strings.TrimSpace(st.Metadata.SourceTrajectoryStepInfo.CascadeID); srcID != "" {
			targetID = srcID
		}
		title, body := formatWaitingNotification(st)
		w.notifyAsync(ctx, Notification{
			Title:     title,
			Body:      body,
			URL:       conversationURL(targetID),
			CascadeID: targetID,
			Tag:       fmt.Sprintf("%d%s", i, targetID),
		})
		return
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
