package webpush

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestAPNSSenderForLA(t *testing.T, baseURL string) *APNSSender {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	store, err := NewAPNSStore(filepath.Join(t.TempDir(), "apns-devices.json"))
	if err != nil {
		t.Fatalf("NewAPNSStore: %v", err)
	}
	return &APNSSender{
		cfg: APNSConfig{
			KeyID:    "KEY1234567",
			TeamID:   "TEAM123456",
			BundleID: "com.antigravity.mobile",
		},
		key:     key,
		store:   store,
		client:  http.DefaultClient,
		baseURL: baseURL,
	}
}

func TestLiveActivityStorePersistenceAndLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "la.json")
	st, err := NewLiveActivityStore(path)
	if err != nil {
		t.Fatalf("NewLiveActivityStore: %v", err)
	}

	startTok := strings.Repeat("ab", 32)
	actTok := strings.Repeat("cd", 32)
	if err := st.UpsertPushToStart("dev-1", startTok, true, "iPhone 16 Pro", true); err != nil {
		t.Fatalf("UpsertPushToStart: %v", err)
	}
	if got := st.ActiveTargetCount(); got != 1 {
		t.Fatalf("expected 1 active target, got %d", got)
	}

	// Before an activity update token exists, ListTargets falls back to Push-to-Start.
	now := time.Now()
	targets := st.ListTargets("cid-1", true, now)
	if len(targets) != 1 || !targets[0].IsStart || targets[0].Token != startTok {
		t.Fatalf("unexpected start targets: %+v", targets)
	}

	// Mark started suppresses duplicate Push-to-Start within TTL.
	st.MarkStarted("dev-1", "cid-1", now)
	if targets := st.ListTargets("cid-1", true, now.Add(time.Minute)); len(targets) != 0 {
		t.Fatalf("expected Push-to-Start deduplicated, got %+v", targets)
	}

	// Once the activity update token arrives, updates route to it.
	if err := st.UpsertActivityToken("dev-1", "cid-1", actTok, true, "iPhone 16 Pro"); err != nil {
		t.Fatalf("UpsertActivityToken: %v", err)
	}
	targets = st.ListTargets("cid-1", true, now)
	if len(targets) != 1 || targets[0].IsStart || targets[0].Token != actTok {
		t.Fatalf("expected update token target, got %+v", targets)
	}

	// Reload from disk and verify persistence.
	st2, err := NewLiveActivityStore(path)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if st2.ActiveTargetCount() != 1 {
		t.Fatalf("expected persisted target count 1, got %d", st2.ActiveTargetCount())
	}

	if err := st2.DisableDevice("dev-1"); err != nil {
		t.Fatalf("DisableDevice: %v", err)
	}
	if st2.ActiveTargetCount() != 0 {
		t.Fatalf("expected 0 active targets after disable, got %d", st2.ActiveTargetCount())
	}
}

func TestAPNSSendLiveActivityHeadersAndPayload(t *testing.T) {
	var (
		gotPath    string
		gotTopic   string
		gotType    string
		gotPrio    string
		gotPayload map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotTopic = r.Header.Get("apns-topic")
		gotType = r.Header.Get("apns-push-type")
		gotPrio = r.Header.Get("apns-priority")
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	apns := newTestAPNSSenderForLA(t, srv.URL)
	tok := strings.Repeat("ef", 32)
	now := time.Unix(1770000000, 0)

	err := apns.SendLiveActivity(context.Background(), LiveActivityTarget{
		DeviceID: "dev-1",
		Token:    tok,
		Sandbox:  true,
	}, LiveActivityPushRequest{
		Event:          "start",
		Priority:       10,
		Timestamp:      now.Unix(),
		StaleDate:      now.Add(30 * time.Minute).Unix(),
		AttributesType: liveActivityAttributesType,
		Attributes: &LiveActivityAttributes{
			ConversationTitle: "修复语音",
			CascadeID:         "cid-abc",
		},
		ContentState: LiveActivityContentState{
			ConversationTitle: "修复语音",
			Status:            "RUNNING",
			StepCount:         4,
			LatestAction:      "正在执行第 4 步…",
			LastUpdated:       float64(now.Unix()),
		},
		AlertTitle:     "修复语音",
		AlertBody:      "正在执行第 4 步…",
		InputPushToken: true,
	})
	if err != nil {
		t.Fatalf("SendLiveActivity: %v", err)
	}
	if gotPath != "/3/device/"+tok {
		t.Fatalf("unexpected APNs path: %q", gotPath)
	}
	if gotTopic != "com.antigravity.mobile.push-type.liveactivity" {
		t.Fatalf("unexpected apns-topic: %q", gotTopic)
	}
	if gotType != "liveactivity" || gotPrio != "10" {
		t.Fatalf("unexpected headers: push-type=%q prio=%q", gotType, gotPrio)
	}
	aps, ok := gotPayload["aps"].(map[string]any)
	if !ok {
		t.Fatalf("missing aps object: %#v", gotPayload)
	}
	if aps["event"] != "start" || aps["attributes-type"] != "AgentActivityAttributes" {
		t.Fatalf("unexpected aps start fields: %#v", aps)
	}
	if aps["input-push-token"] != float64(1) {
		t.Fatalf("expected input-push-token=1, got %#v", aps["input-push-token"])
	}
	alert, _ := aps["alert"].(map[string]any)
	if alert["sound"] != "" || alert["title"] != "修复语音" {
		t.Fatalf("expected silent alert for push-to-start, got %#v", alert)
	}
}

func TestLiveActivityDispatcherAndWatcherFlow(t *testing.T) {
	apns := newTestAPNSSenderForLA(t, "")
	laStore, err := NewLiveActivityStore(filepath.Join(t.TempDir(), "la.json"))
	if err != nil {
		t.Fatalf("NewLiveActivityStore: %v", err)
	}
	startTok := strings.Repeat("11", 32)
	actTok := strings.Repeat("22", 32)
	if err := laStore.UpsertPushToStart("dev-1", startTok, true, "Test iPhone", true); err != nil {
		t.Fatalf("UpsertPushToStart: %v", err)
	}

	var (
		mu       sync.Mutex
		recorded []LiveActivityPushRequest
	)
	apns.sendLiveActivityFn = func(_ context.Context, _ LiveActivityTarget, req LiveActivityPushRequest) error {
		mu.Lock()
		recorded = append(recorded, req)
		mu.Unlock()
		return nil
	}

	disp := NewLiveActivityDispatcher(apns, laStore)
	curTime := time.Unix(1770000100, 0)
	disp.nowFunc = func() time.Time { return curTime }

	// 1. First sync triggers Push-to-Start.
	disp.SyncState(context.Background(), "cid-1", "重构登录页", "RUNNING", 1, "正在分析代码", false)
	// Simulate iOS reporting the update token for the newly started activity.
	if err := laStore.UpsertActivityToken("dev-1", "cid-1", actTok, true, "Test iPhone"); err != nil {
		t.Fatalf("UpsertActivityToken: %v", err)
	}

	// 2. Waiting approval is a critical transition and pushes immediately without waiting throttle.
	curTime = curTime.Add(1 * time.Second)
	disp.SyncState(context.Background(), "cid-1", "重构登录页", "WAITING_APPROVAL", 2, "待确认命令: go test ./...", true)

	// 3. End session pushes event="end" and clears activity token.
	curTime = curTime.Add(2 * time.Second)
	disp.EndSession(context.Background(), "cid-1", "重构登录页", "COMPLETED", 3)

	mu.Lock()
	defer mu.Unlock()
	if len(recorded) != 3 {
		t.Fatalf("expected 3 pushes (start, update, end), got %d: %+v", len(recorded), recorded)
	}
	if recorded[0].Event != "start" || !recorded[0].InputPushToken {
		t.Fatalf("expected first event start, got %+v", recorded[0])
	}
	if recorded[1].Event != "update" || !recorded[1].ContentState.HasPendingAction || recorded[1].ContentState.Status != "WAITING_APPROVAL" {
		t.Fatalf("expected second event waiting approval update, got %+v", recorded[1])
	}
	if recorded[2].Event != "end" || recorded[2].ContentState.Status != "COMPLETED" {
		t.Fatalf("expected third event completed end, got %+v", recorded[2])
	}
}

func TestLiveActivityHandlerRoutes(t *testing.T) {
	vapid, err := LoadOrCreateVAPID(filepath.Join(t.TempDir(), "vapid.json"))
	if err != nil {
		t.Fatalf("LoadOrCreateVAPID: %v", err)
	}
	store, err := NewStore(filepath.Join(t.TempDir(), "subs.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	apns := newTestAPNSSenderForLA(t, "")
	laStore, err := NewLiveActivityStore(filepath.Join(t.TempDir(), "la.json"))
	if err != nil {
		t.Fatalf("NewLiveActivityStore: %v", err)
	}
	disp := NewLiveActivityDispatcher(apns, laStore)

	sender := NewSender(vapid, store).WithAPNS(apns).WithLiveActivity(disp)
	mux := http.NewServeMux()
	NewHandler(vapid, store, sender).Register(mux)

	body := bytes.NewBufferString(`{"deviceId":"dev-http","pushToStartToken":"` + strings.Repeat("aa", 32) + `","sandbox":true,"label":"iPhone","enabled":true}`)
	req := httptest.NewRequest(http.MethodPost, APNSLiveActivityRegisterPath, body)
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Origin", "http://127.0.0.1:8765")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("register returned %d: %s", rr.Code, rr.Body.String())
	}
	if sender.SubscriberCount() != 1 {
		t.Fatalf("expected SubscriberCount to include Live Activity device, got %d", sender.SubscriberCount())
	}

	unregBody := bytes.NewBufferString(`{"deviceId":"dev-http","disableAll":true}`)
	req2 := httptest.NewRequest(http.MethodPost, APNSLiveActivityUnregisterPath, unregBody)
	req2.Host = "127.0.0.1:8765"
	req2.Header.Set("Origin", "http://127.0.0.1:8765")
	rr2 := httptest.NewRecorder()
	mux.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("unregister returned %d: %s", rr2.Code, rr2.Body.String())
	}
	if sender.SubscriberCount() != 0 {
		t.Fatalf("expected SubscriberCount 0 after disableAll, got %d", sender.SubscriberCount())
	}
}

func TestExtractLiveActivitySnapshot(t *testing.T) {
	steps := []upstreamStep{
		{Type: "CORTEX_STEP_TYPE_USER_INPUT"},
		{
			Type:   "CORTEX_STEP_TYPE_GENERIC",
			Status: "CORTEX_STEP_STATUS_DONE",
			ToolCall: &upstreamToolCall{
				Name: "update_steps",
			},
			Generic: &struct {
				Name   string                     `json:"name"`
				Args   map[string]json.RawMessage `json:"args"`
				Result *struct {
					StepRenderInfo *struct {
						Title    string `json:"title"`
						Markdown string `json:"markdown"`
					} `json:"stepRenderInfo"`
				} `json:"result"`
			}{
				Result: &struct {
					StepRenderInfo *struct {
						Title    string `json:"title"`
						Markdown string `json:"markdown"`
					} `json:"stepRenderInfo"`
				}{
					StepRenderInfo: &struct {
						Title    string `json:"title"`
						Markdown string `json:"markdown"`
					}{
						Markdown: "- [x] 排查日志\n- [>] 定位排队锁冲突\n- [ ] 输出修复方案",
					},
				},
			},
		},
		{
			Type:   "CORTEX_STEP_TYPE_GENERIC",
			Status: "CORTEX_STEP_STATUS_DONE",
			ToolCall: &upstreamToolCall{
				Name:          "update_focus",
				ArgumentsJSON: `{"focus":"正在检查 Orca 任务调度队列源码"}`,
			},
		},
		{
			Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
			Status: "CORTEX_STEP_STATUS_RUNNING",
			RunCommand: &struct {
				CommandLine         string `json:"commandLine"`
				ProposedCommandLine string `json:"proposedCommandLine"`
				IsDaemon            bool   `json:"isDaemon"`
			}{
				CommandLine: "mvn test -Dtest=OrcaQueueTest --token=secret123",
			},
		},
		{
			Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
			Status: "CORTEX_STEP_STATUS_RUNNING",
			ToolCall: &upstreamToolCall{
				Name:          "run_command",
				ArgumentsJSON: `{"isDaemon":true}`,
			},
			RunCommand: &struct {
				CommandLine         string `json:"commandLine"`
				ProposedCommandLine string `json:"proposedCommandLine"`
				IsDaemon            bool   `json:"isDaemon"`
			}{
				CommandLine: "npm run dev",
			},
		},
	}

	snap := extractLiveActivitySnapshot(steps)
	if snap.LatestAction != "1/3 · 正在检查 Orca 任务调度队列源码" {
		t.Fatalf("unexpected LatestAction: %q", snap.LatestAction)
	}
	if snap.RunningTaskCount != 1 {
		t.Fatalf("expected daemon task excluded, got RunningTaskCount=%d", snap.RunningTaskCount)
	}
	if strings.Contains(snap.ActiveTaskCommand, "secret123") || !strings.Contains(snap.ActiveTaskCommand, "[已隐藏]") {
		t.Fatalf("expected secret redacted in ActiveTaskCommand, got %q", snap.ActiveTaskCommand)
	}

	// Verify harmless flags like -p are NOT redacted and new turn does not fall back to previous turn.
	if got := sanitizePushText("mkdir -p /tmp/demo && go test -p 4 ./..."); got != "mkdir -p /tmp/demo && go test -p 4 ./..." {
		t.Fatalf("unexpected redaction of harmless flags: %q", got)
	}
	newTurnSteps := []upstreamStep{
		{
			Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
			Status: "CORTEX_STEP_STATUS_DONE",
			RunCommand: &struct {
				CommandLine         string `json:"commandLine"`
				ProposedCommandLine string `json:"proposedCommandLine"`
				IsDaemon            bool   `json:"isDaemon"`
			}{CommandLine: "old-command"},
		},
		{Type: "CORTEX_STEP_TYPE_USER_INPUT"},
	}
	newTurnSnap := extractLiveActivitySnapshot(newTurnSteps)
	if newTurnSnap.LatestAction != "" {
		t.Fatalf("expected empty LatestAction at start of new turn, got %q", newTurnSnap.LatestAction)
	}
}

func TestStreamingDecoderAndDeviceTokenDedup(t *testing.T) {
	payload := `{"extra":123,"steps":[{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"### **已经全部提交**并更新 [watcher.go](file:///tmp/watcher.go)（含 ` + "`-race`" + `）\n详细说明..."}}]}`
	steps, err := decodeUpstreamStepsStreaming(strings.NewReader(payload))
	if err != nil || len(steps) != 1 {
		t.Fatalf("streaming decode failed: len=%d err=%v", len(steps), err)
	}
	snap := extractLiveActivitySnapshot(steps)
	if strings.Contains(snap.FinalReplySummary, "**") || strings.Contains(snap.FinalReplySummary, "file://") || !strings.Contains(snap.FinalReplySummary, "watcher.go") {
		t.Fatalf("unexpected FinalReplySummary markdown leakage: %q", snap.FinalReplySummary)
	}

	st, err := NewLiveActivityStore(filepath.Join(t.TempDir(), "la-dedup.json"))
	if err != nil {
		t.Fatalf("NewLiveActivityStore: %v", err)
	}
	tok := strings.Repeat("55", 32)
	_ = st.UpsertPushToStart("old-dev", tok, true, "Old", true)
	_ = st.UpsertPushToStart("new-dev", tok, true, "New", true)
	if st.ActiveTargetCount() != 1 {
		t.Fatalf("expected duplicate pushToStartToken deduplicated across deviceIds, got %d", st.ActiveTargetCount())
	}
}

func TestLateActivityTokenReceivesPendingEnd(t *testing.T) {
	apns := newTestAPNSSenderForLA(t, "")
	laStore, err := NewLiveActivityStore(filepath.Join(t.TempDir(), "la-late.json"))
	if err != nil {
		t.Fatalf("NewLiveActivityStore: %v", err)
	}
	startTok := strings.Repeat("33", 32)
	actTok := strings.Repeat("44", 32)
	_ = laStore.UpsertPushToStart("dev-late", startTok, true, "Test iPhone", true)

	var (
		mu       sync.Mutex
		recorded []LiveActivityPushRequest
	)
	apns.sendLiveActivityFn = func(_ context.Context, _ LiveActivityTarget, req LiveActivityPushRequest) error {
		mu.Lock()
		recorded = append(recorded, req)
		mu.Unlock()
		return nil
	}

	disp := NewLiveActivityDispatcher(apns, laStore)
	now := time.Unix(1770000500, 0)
	disp.nowFunc = func() time.Time { return now }

	// Start and end BEFORE iOS reports its per-activity update token.
	disp.SyncState(context.Background(), "cid-fast", "短任务", "RUNNING", 1, "正在快速处理", false)
	now = now.Add(2 * time.Second)
	disp.EndSessionWithSummary(context.Background(), "cid-fast", "短任务", "COMPLETED", 2, "已修复完毕", liveActivityEndRetention)

	// Now iOS reports the activityToken late -> dispatcher must immediately push the cached "end".
	_ = laStore.UpsertActivityToken("dev-late", "cid-fast", actTok, true, "Test iPhone")
	disp.OnActivityTokenRegistered(context.Background(), "dev-late", "cid-fast")

	mu.Lock()
	defer mu.Unlock()
	if len(recorded) != 2 || recorded[0].Event != "start" || recorded[1].Event != "end" {
		t.Fatalf("expected [start, late end], got %+v", recorded)
	}
	if recorded[1].ContentState.LatestAction != "已修复完毕" {
		t.Fatalf("expected cached final summary on late end, got %q", recorded[1].ContentState.LatestAction)
	}
}

func TestLiveActivityOverflowSummaryAndHysteresis(t *testing.T) {
	apns := newTestAPNSSenderForLA(t, "")
	laStore, err := NewLiveActivityStore(filepath.Join(t.TempDir(), "la-overflow.json"))
	if err != nil {
		t.Fatalf("NewLiveActivityStore: %v", err)
	}
	startTok := strings.Repeat("66", 32)
	_ = laStore.UpsertPushToStart("dev-ov", startTok, true, "Test iPhone", true)

	apns.sendLiveActivityFn = func(_ context.Context, _ LiveActivityTarget, _ LiveActivityPushRequest) error {
		return nil
	}

	disp := NewLiveActivityDispatcher(apns, laStore)
	now := time.Unix(1770001000, 0)
	disp.nowFunc = func() time.Time { return now }

	// 1. 1..5 concurrent runs -> pure 5 independent cards, no overflow summary card.
	for i := 1; i <= 5; i++ {
		now = now.Add(time.Second)
		cid := "cid-" + string(rune('0'+i))
		disp.SyncState(context.Background(), cid, "任务"+string(rune('0'+i)), "RUNNING", i, "正在执行", false)
	}
	snaps := disp.ActiveSnapshots()
	if len(snaps) != 5 {
		t.Fatalf("expected 5 direct cards at N=5, got %d", len(snaps))
	}
	for _, s := range snaps {
		if s.CascadeID == liveActivityOverflowSummaryID {
			t.Fatalf("unexpected overflow summary card at N=5: %+v", s)
		}
	}

	// 2. 6th and 7th runs -> enter 4+1 overflow mode (4 direct + 1 summary card = 5 total).
	for i := 6; i <= 7; i++ {
		now = now.Add(time.Second)
		cid := "cid-" + string(rune('0'+i))
		disp.SyncState(context.Background(), cid, "任务"+string(rune('0'+i)), "RUNNING", i, "正在执行", false)
	}
	snaps = disp.ActiveSnapshots()
	if len(snaps) != 5 {
		t.Fatalf("expected exactly 5 displayed cards at N=7 (4+1), got %d", len(snaps))
	}
	last := snaps[len(snaps)-1]
	if last.CascadeID != liveActivityOverflowSummaryID {
		t.Fatalf("expected 5th slot to be overflow summary card, got %q", last.CascadeID)
	}
	if last.State.ConversationTitle != "其余 3 个对话运行中" || last.State.StepCount != 3 {
		t.Fatalf("unexpected overflow summary state at N=7: %+v", last.State)
	}

	// 3. 7th run becomes WAITING_APPROVAL -> preempts a non-pending direct slot into top 4.
	now = now.Add(2 * time.Second)
	disp.SyncState(context.Background(), "cid-7", "任务7", "WAITING_APPROVAL", 8, "待确认命令: rm", true)
	snaps = disp.ActiveSnapshots()
	if len(snaps) != 5 {
		t.Fatalf("expected 5 cards after preemption, got %d", len(snaps))
	}
	if snaps[0].CascadeID != "cid-7" || !snaps[0].State.HasPendingAction {
		t.Fatalf("expected pending cid-7 promoted to first slot, got %+v", snaps[0])
	}
	if snaps[4].CascadeID != liveActivityOverflowSummaryID || snaps[4].State.StepCount != 3 {
		t.Fatalf("expected overflow summary still holding 3 others, got %+v", snaps[4])
	}

	// 4. End 2 overflow runs (7 -> 6 -> 5): hysteresis keeps 4+1 mode at N=5 without 5<->6 churn.
	now = now.Add(2 * time.Second)
	disp.EndSession(context.Background(), "cid-6", "任务6", "COMPLETED", 6)
	now = now.Add(2 * time.Second)
	disp.EndSession(context.Background(), "cid-1", "任务1", "COMPLETED", 1)
	snaps = disp.ActiveSnapshots()
	if len(snaps) != 5 || snaps[4].CascadeID != liveActivityOverflowSummaryID || snaps[4].State.StepCount != 1 {
		t.Fatalf("expected hysteresis 4+1 (1 in summary) at N=5, got %+v", snaps)
	}

	// 5. End 1 more run (5 -> 4): exits overflow mode cleanly -> 4 pure independent cards, summary dismissed.
	now = now.Add(2 * time.Second)
	disp.EndSession(context.Background(), "cid-2", "任务2", "COMPLETED", 2)
	snaps = disp.ActiveSnapshots()
	if len(snaps) != 4 {
		t.Fatalf("expected 4 independent cards after exiting overflow at N=4, got %d: %+v", len(snaps), snaps)
	}
	for _, s := range snaps {
		if s.CascadeID == liveActivityOverflowSummaryID {
			t.Fatalf("overflow summary should be dismissed at N=4, still present: %+v", s)
		}
	}
}
