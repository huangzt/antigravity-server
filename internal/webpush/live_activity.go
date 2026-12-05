package webpush

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func liveActivityDebugEnabled() bool {
	v := os.Getenv("AGY_DEBUG")
	return v != "" && v != "0"
}

const (
	APNSLiveActivityRegisterPath   = "/__agy/api/push/apns/live-activity/register"
	APNSLiveActivityUnregisterPath = "/__agy/api/push/apns/live-activity/unregister"
	APNSLiveActivityTestPath       = "/__agy/api/push/apns/live-activity/test"
	APNSLiveActivityActivePath     = "/__agy/api/push/apns/live-activity/active"

	liveActivityAttributesType      = "AgentActivityAttributes"
	liveActivityTestCascadeID       = "la-test-preview"
	liveActivityOverflowSummaryID   = "__agy_overflow_summary__"
	liveActivityMaxConcurrentCards  = 5
	liveActivityOverflowDirectSlots = 4
	liveActivityMinRoutineInterval  = 15 * time.Second
	liveActivityStartRunTTL         = 90 * time.Second // if iOS never reports an activityToken within 90s (e.g. swallowed while foregrounded), allow retry
	liveActivityMemberTTL           = 30 * time.Minute
	liveActivityStaleTTL            = 30 * time.Minute
	liveActivityEndRetention        = 10 * time.Minute // keep completed Lock Screen card visible; Dynamic Island collapses immediately on event="end"
	liveActivityTestEndRetention    = 15 * time.Second
	liveActivityFailBaseBackoff     = 15 * time.Second
	liveActivityFailMaxBackoff      = 5 * time.Minute
	liveActivityMaxPayloadBytes     = 4096
	liveActivityMaxCoalesceWorkers  = 4
)

// LiveActivityAttributes mirrors Swift AgentActivityAttributes static fields
// required by APNs Push-to-Start (event="start").
type LiveActivityAttributes struct {
	ConversationTitle string `json:"conversationTitle"`
	CascadeID         string `json:"cascadeId"`
}

// LiveActivityContentState mirrors Swift AgentActivityAttributes.ContentState
// field-for-field. Timestamps are encoded as Unix epoch seconds (1970).
type LiveActivityContentState struct {
	ConversationTitle string  `json:"conversationTitle"`
	Status            string  `json:"status"` // "RUNNING", "WAITING_APPROVAL", "COMPLETED", "FAILED", "CANCELLED"
	StepCount         int     `json:"stepCount"`
	LatestAction      string  `json:"latestAction"`
	RunningTaskCount  int     `json:"runningTaskCount"`
	ActiveTaskTitle   string  `json:"activeTaskTitle,omitempty"`
	ActiveTaskCommand string  `json:"activeTaskCommand,omitempty"`
	HasPendingAction  bool    `json:"hasPendingAction"`
	StartedAt         float64 `json:"startedAt,omitempty"`
	LastUpdated       float64 `json:"lastUpdated"`
}

// LiveActivityDevice stores a single iOS device's Live Activity tokens.
type LiveActivityDevice struct {
	DeviceID         string            `json:"deviceId"`
	PushToStartToken string            `json:"pushToStartToken,omitempty"`
	ActivityTokens   map[string]string `json:"activityTokens,omitempty"`  // cascadeId -> update push token
	StartedCascades  map[string]int64  `json:"startedCascades,omitempty"` // cascadeId -> unix sec of last Push-to-Start
	Sandbox          bool              `json:"sandbox"`
	Enabled          bool              `json:"enabled"`
	Label            string            `json:"label,omitempty"`
	UpdatedAt        int64             `json:"updatedAt"`
}

// LiveActivityTarget describes one push destination for a specific cascade.
type LiveActivityTarget struct {
	DeviceID string
	Token    string
	Sandbox  bool
	IsStart  bool
	Label    string
}

// LiveActivityStore persists iOS Live Activity tokens across server restarts.
type LiveActivityStore struct {
	path    string
	mu      sync.RWMutex
	devices map[string]*LiveActivityDevice
}

// NewLiveActivityStore loads or creates a persistent LiveActivityStore at path.
func NewLiveActivityStore(path string) (*LiveActivityStore, error) {
	s := &LiveActivityStore{
		path:    path,
		devices: make(map[string]*LiveActivityDevice),
	}
	if strings.TrimSpace(path) == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var list []*LiveActivityDevice
	if err := json.Unmarshal(data, &list); err == nil {
		for _, d := range list {
			if d == nil {
				continue
			}
			id := sanitizeDeviceID(d.DeviceID)
			if id == "" {
				continue
			}
			d.DeviceID = id
			if tok, ok := sanitizeAPNSToken(d.PushToStartToken); ok {
				d.PushToStartToken = tok
			} else {
				d.PushToStartToken = ""
			}
			cleanTokens := make(map[string]string, len(d.ActivityTokens))
			for cid, raw := range d.ActivityTokens {
				cid = strings.TrimSpace(cid)
				if cid == "" {
					continue
				}
				if tok, ok := sanitizeAPNSToken(raw); ok {
					cleanTokens[cid] = tok
				}
			}
			d.ActivityTokens = cleanTokens
			if d.StartedCascades == nil {
				d.StartedCascades = make(map[string]int64)
			}
			s.devices[id] = d
		}
	}
	return s, nil
}

func sanitizeDeviceID(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 0 || len(s) > 128 {
		return ""
	}
	return s
}

func (s *LiveActivityStore) saveLocked() error {
	if strings.TrimSpace(s.path) == "" {
		return nil
	}
	list := make([]*LiveActivityDevice, 0, len(s.devices))
	for _, d := range s.devices {
		list = append(list, d)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *LiveActivityStore) ensureDeviceLocked(deviceID string) *LiveActivityDevice {
	d, ok := s.devices[deviceID]
	if !ok {
		d = &LiveActivityDevice{
			DeviceID:        deviceID,
			Enabled:         true,
			ActivityTokens:  make(map[string]string),
			StartedCascades: make(map[string]int64),
		}
		s.devices[deviceID] = d
	}
	if d.ActivityTokens == nil {
		d.ActivityTokens = make(map[string]string)
	}
	if d.StartedCascades == nil {
		d.StartedCascades = make(map[string]int64)
	}
	return d
}

// UpsertPushToStart registers or updates a device's Push-to-Start token and enabled state.
// Deduplicates identical pushToStartToken values across stale deviceIds (e.g. after reinstall).
func (s *LiveActivityStore) UpsertPushToStart(deviceID, startToken string, sandbox bool, label string, enabled bool) error {
	id := sanitizeDeviceID(deviceID)
	if id == "" {
		return errors.New("缺少设备标识")
	}
	cleanTok := ""
	if strings.TrimSpace(startToken) != "" {
		tok, ok := sanitizeAPNSToken(startToken)
		if !ok {
			return errors.New("灵动岛启动令牌格式无效")
		}
		cleanTok = tok
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if cleanTok != "" {
		for otherID, other := range s.devices {
			if otherID != id && other.PushToStartToken == cleanTok {
				other.PushToStartToken = ""
				if len(other.ActivityTokens) == 0 {
					delete(s.devices, otherID)
				}
			}
		}
	}
	d := s.ensureDeviceLocked(id)
	if cleanTok != "" {
		if d.PushToStartToken != "" && d.PushToStartToken != cleanTok {
			// Token rotated (e.g. reinstall/re-sign): clear prior start guards so active runs can push-to-start immediately.
			clear(d.StartedCascades)
		}
		d.PushToStartToken = cleanTok
	}
	d.Sandbox = sandbox
	d.Enabled = enabled
	if lbl := strings.TrimSpace(label); lbl != "" {
		d.Label = lbl
	} else if d.Label == "" {
		d.Label = "iOS App"
	}
	d.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// UpsertActivityToken stores the per-activity update push token for (deviceID, cascadeID).
func (s *LiveActivityStore) UpsertActivityToken(deviceID, cascadeID, activityToken string, sandbox bool, label string) error {
	id := sanitizeDeviceID(deviceID)
	if id == "" {
		return errors.New("缺少设备标识")
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return errors.New("缺少对话标识")
	}
	tok, ok := sanitizeAPNSToken(activityToken)
	if !ok {
		return errors.New("灵动岛更新令牌格式无效")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.ensureDeviceLocked(id)
	d.ActivityTokens[cid] = tok
	d.Sandbox = sandbox
	if lbl := strings.TrimSpace(label); lbl != "" {
		d.Label = lbl
	}
	d.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// RemoveActivityToken drops the update push token for a finished or dismissed cascade.
func (s *LiveActivityStore) RemoveActivityToken(deviceID, cascadeID string) error {
	id := sanitizeDeviceID(deviceID)
	cid := strings.TrimSpace(cascadeID)
	if id == "" || cid == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[id]
	if !ok {
		return nil
	}
	if _, exists := d.ActivityTokens[cid]; !exists {
		return nil
	}
	delete(d.ActivityTokens, cid)
	d.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// ClearPushToStartToken removes a stale or rejected Push-to-Start token.
func (s *LiveActivityStore) ClearPushToStartToken(deviceID, token string) {
	id := sanitizeDeviceID(deviceID)
	if id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[id]
	if !ok {
		return
	}
	if token == "" || d.PushToStartToken == token {
		d.PushToStartToken = ""
		d.UpdatedAt = time.Now().Unix()
		_ = s.saveLocked()
	}
}

// DisableDevice disables Live Activity pushing for deviceID and clears active tokens.
func (s *LiveActivityStore) DisableDevice(deviceID string) error {
	id := sanitizeDeviceID(deviceID)
	if id == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[id]
	if !ok {
		return nil
	}
	d.Enabled = false
	clear(d.ActivityTokens)
	clear(d.StartedCascades)
	d.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// MarkStarted records that a Push-to-Start event was sent for (deviceID, cascadeID).
func (s *LiveActivityStore) MarkStarted(deviceID, cascadeID string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[deviceID]
	if !ok {
		return
	}
	if d.StartedCascades == nil {
		d.StartedCascades = make(map[string]int64)
	}
	d.StartedCascades[cascadeID] = now.Unix()
	_ = s.saveLocked()
}

// ClearStarted removes the Push-to-Start marker for (deviceID, cascadeID).
func (s *LiveActivityStore) ClearStarted(deviceID, cascadeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.devices[deviceID]
	if !ok || d.StartedCascades == nil {
		return
	}
	if _, exists := d.StartedCascades[cascadeID]; exists {
		delete(d.StartedCascades, cascadeID)
		_ = s.saveLocked()
	}
}

// ClearStartedForCascade clears Push-to-Start markers across all devices when a cascade ends.
func (s *LiveActivityStore) ClearStartedForCascade(cascadeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, d := range s.devices {
		if d.StartedCascades != nil {
			if _, exists := d.StartedCascades[cascadeID]; exists {
				delete(d.StartedCascades, cascadeID)
				changed = true
			}
		}
	}
	if changed {
		_ = s.saveLocked()
	}
}

// ListTrackedCascades returns all cascade IDs that currently hold an active
// update token on any enabled device (used to reconcile stale cards after reconnect).
func (s *LiveActivityStore) ListTrackedCascades() []string {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := make(map[string]struct{})
	var out []string
	for _, d := range s.devices {
		if !d.Enabled {
			continue
		}
		for cid, tok := range d.ActivityTokens {
			if tok == "" || strings.HasPrefix(cid, "la-test-") || cid == liveActivityOverflowSummaryID {
				continue
			}
			if _, ok := seen[cid]; !ok {
				seen[cid] = struct{}{}
				out = append(out, cid)
			}
		}
	}
	return out
}

// ActiveTargetCount returns the number of enabled devices that hold at least
// one Push-to-Start or active Live Activity token.
func (s *LiveActivityStore) ActiveTargetCount() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, d := range s.devices {
		if d.Enabled && (d.PushToStartToken != "" || len(d.ActivityTokens) > 0) {
			n++
		}
	}
	return n
}

// ListTargets returns push targets for cascadeID. When includeStart is true,
// devices without an active update token for cascadeID fall back to their
// Push-to-Start token unless already started within liveActivityStartRunTTL.
func (s *LiveActivityStore) ListTargets(cascadeID string, includeStart bool, now time.Time) []LiveActivityTarget {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []LiveActivityTarget
	for _, d := range s.devices {
		if !d.Enabled {
			continue
		}
		if tok, ok := d.ActivityTokens[cascadeID]; ok && tok != "" {
			out = append(out, LiveActivityTarget{
				DeviceID: d.DeviceID,
				Token:    tok,
				Sandbox:  d.Sandbox,
				IsStart:  false,
				Label:    d.Label,
			})
			continue
		}
		if includeStart && d.PushToStartToken != "" {
			if startedSec, ok := d.StartedCascades[cascadeID]; ok && now.Sub(time.Unix(startedSec, 0)) < liveActivityStartRunTTL {
				continue
			}
			out = append(out, LiveActivityTarget{
				DeviceID: d.DeviceID,
				Token:    d.PushToStartToken,
				Sandbox:  d.Sandbox,
				IsStart:  true,
				Label:    d.Label,
			})
		}
	}
	return out
}

// ListStartDevices returns enabled devices capable of Push-to-Start, optionally filtered by deviceID.
func (s *LiveActivityStore) ListStartDevices(deviceID string) []LiveActivityTarget {
	if s == nil {
		return nil
	}
	filterID := sanitizeDeviceID(deviceID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []LiveActivityTarget
	for _, d := range s.devices {
		if !d.Enabled || d.PushToStartToken == "" {
			continue
		}
		if filterID != "" && d.DeviceID != filterID {
			continue
		}
		out = append(out, LiveActivityTarget{
			DeviceID: d.DeviceID,
			Token:    d.PushToStartToken,
			Sandbox:  d.Sandbox,
			IsStart:  true,
			Label:    d.Label,
		})
	}
	return out
}

// LiveActivityPushRequest represents one APNs Live Activity HTTP/2 delivery.
type LiveActivityPushRequest struct {
	Event          string
	Priority       int
	Timestamp      int64
	StaleDate      int64
	DismissalDate  int64 // >0 sets explicit dismissal-date; <0 omits it (Apple default retention)
	AttributesType string
	Attributes     *LiveActivityAttributes
	ContentState   LiveActivityContentState
	AlertTitle     string
	AlertBody      string
	InputPushToken bool
}

// SendLiveActivity delivers a Live Activity start/update/end push directly to Apple APNs.
func (a *APNSSender) SendLiveActivity(ctx context.Context, target LiveActivityTarget, req LiveActivityPushRequest) error {
	if a == nil {
		return errors.New("服务端未初始化 APNs")
	}
	if a.sendLiveActivityFn != nil {
		return a.sendLiveActivityFn(ctx, target, req)
	}
	if !a.Configured() {
		return errors.New("服务端尚未配置 APNs .p8 推送密钥")
	}
	jwt, err := a.providerJWT()
	if err != nil {
		return err
	}

	host := a.baseURL
	if host == "" {
		if target.Sandbox || a.cfg.Sandbox {
			host = apnsSandboxHost
		} else {
			host = apnsProdHost
		}
	}

	rawBody, err := marshalLiveActivityAPNsPayload(req)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(host, "/")+"/3/device/"+target.Token, bytes.NewReader(rawBody))
	if err != nil {
		return err
	}
	priority := "10"
	if req.Priority == 5 {
		priority = "5"
	}
	httpReq.Header.Set("authorization", "bearer "+jwt)
	httpReq.Header.Set("apns-topic", a.cfg.BundleID+".push-type.liveactivity")
	httpReq.Header.Set("apns-push-type", "liveactivity")
	httpReq.Header.Set("apns-priority", priority)
	httpReq.Header.Set("content-type", "application/json")

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	respStr := strings.TrimSpace(string(respBytes))
	if resp.StatusCode == http.StatusGone || (resp.StatusCode == http.StatusBadRequest && (strings.Contains(respStr, "BadDeviceToken") || strings.Contains(respStr, "Unregistered"))) {
		return ErrSubscriptionGone
	}
	return fmt.Errorf("APNs LiveActivity HTTP %d: %s", resp.StatusCode, respStr)
}

func marshalLiveActivityAPNsPayload(req LiveActivityPushRequest) ([]byte, error) {
	build := func(r LiveActivityPushRequest) ([]byte, error) {
		ts := r.Timestamp
		if ts <= 0 {
			ts = time.Now().Unix()
		}
		aps := map[string]any{
			"timestamp":     ts,
			"event":         r.Event,
			"content-state": r.ContentState,
		}
		if r.Event == "start" {
			attrType := r.AttributesType
			if attrType == "" {
				attrType = liveActivityAttributesType
			}
			aps["attributes-type"] = attrType
			aps["attributes"] = r.Attributes
			if r.InputPushToken {
				aps["input-push-token"] = 1
			}
			title := strings.TrimSpace(r.AlertTitle)
			body := strings.TrimSpace(r.AlertBody)
			if title == "" {
				title = "Antigravity"
			}
			if body == "" {
				body = "Agent 正在执行任务"
			}
			// Apple liveactivitiesd requires aps.alert on Push-to-Start; empty sound keeps it silent.
			aps["alert"] = map[string]string{
				"title": title,
				"body":  body,
				"sound": "",
			}
		}
		if r.StaleDate > 0 && r.Event != "end" {
			aps["stale-date"] = r.StaleDate
		}
		if r.Event == "end" && r.DismissalDate > 0 {
			aps["dismissal-date"] = r.DismissalDate
		}
		return json.Marshal(map[string]any{"aps": aps})
	}

	raw, err := build(req)
	if err != nil {
		return nil, err
	}
	if len(raw) <= liveActivityMaxPayloadBytes {
		return raw, nil
	}
	// Graceful degradation if a CJK-heavy payload ever approaches Apple's 4 KB cap.
	trimmed := req
	trimmed.ContentState.ActiveTaskCommand = compactLine(trimmed.ContentState.ActiveTaskCommand, 32)
	trimmed.ContentState.LatestAction = compactLine(trimmed.ContentState.LatestAction, 48)
	trimmed.AlertBody = compactLine(trimmed.AlertBody, 48)
	raw, err = build(trimmed)
	if err != nil {
		return nil, err
	}
	if len(raw) > liveActivityMaxPayloadBytes {
		return nil, fmt.Errorf("live activity payload too large (%d bytes)", len(raw))
	}
	return raw, nil
}

type liveActivityMember struct {
	pending  bool
	lastSeen time.Time
	title    string
	steps    int
}

type liveActivityTrack struct {
	lastHashByDevice map[string]string
	lastSentByDevice map[string]time.Time
	lastStatus       string
	lastPending      bool
	startedAt        time.Time
	retryAfter       map[string]time.Time
	failCount        map[string]int
}

type liveActivityPoolEntry struct {
	cascadeID string
	state     LiveActivityContentState
	pending   bool
	firstSeen time.Time
	lastSeen  time.Time
}

type liveActivitySlotDiff struct {
	demoted        []liveActivityPoolEntry
	promoted       []liveActivityPoolEntry
	summaryUpsert  *LiveActivityContentState
	summaryDismiss bool
}

type liveActivityEndedSnapshot struct {
	title       string
	finalStatus string
	stepCount   int
	summary     string
	retention   time.Duration
	endedAt     time.Time
}

type liveActivityQueuedJob struct {
	cascadeID string
	run       func(ctx context.Context)
}

// LiveActivityDispatcher converts Antigravity summary updates into serialized,
// throttled, card-capped APNs Live Activity pushes (up to 5 independent cards,
// switching smoothly to 4 independent cards + 1 overflow summary card with
// hysteresis when 6+ conversations run concurrently).
type LiveActivityDispatcher struct {
	mu                sync.Mutex
	apns              *APNSSender
	store             *LiveActivityStore
	nowFunc           func() time.Time
	tracks            map[string]*liveActivityTrack
	members           map[string]*liveActivityMember // conversations currently assigned a direct card slot
	activePool        map[string]*liveActivityPoolEntry
	overflowMode      bool
	overflowStartedAt time.Time
	endedAt           map[string]time.Time
	endedSnapshots    map[string]liveActivityEndedSnapshot
	latestStates      map[string]LiveActivityContentState // currently displayed cards (direct + optional summary)
	cascadeStripes    [64]sync.Mutex

	coalesceMu       sync.Mutex
	pendingJobs      map[string]liveActivityQueuedJob
	coalesceInFlight map[string]bool
	coalesceWorkers  int

	testSeq atomic.Int64
}

// NewLiveActivityDispatcher creates a dispatcher backed by apns and store.
func NewLiveActivityDispatcher(apns *APNSSender, store *LiveActivityStore) *LiveActivityDispatcher {
	return &LiveActivityDispatcher{
		apns:             apns,
		store:            store,
		nowFunc:          time.Now,
		tracks:           make(map[string]*liveActivityTrack),
		members:          make(map[string]*liveActivityMember),
		activePool:       make(map[string]*liveActivityPoolEntry),
		endedAt:          make(map[string]time.Time),
		endedSnapshots:   make(map[string]liveActivityEndedSnapshot),
		latestStates:     make(map[string]LiveActivityContentState),
		pendingJobs:      make(map[string]liveActivityQueuedJob),
		coalesceInFlight: make(map[string]bool),
	}
}

// Store returns the underlying LiveActivityStore.
func (d *LiveActivityDispatcher) Store() *LiveActivityStore {
	if d == nil {
		return nil
	}
	return d.store
}

// Active reports whether APNs is configured and at least one iOS device has
// Live Activity enabled.
func (d *LiveActivityDispatcher) Active() bool {
	return d != nil && d.apns != nil && d.apns.Configured() && d.store != nil && d.store.ActiveTargetCount() > 0
}

func (d *LiveActivityDispatcher) lockCascade(cascadeID string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(cascadeID))
	idx := h.Sum32() & 63
	d.cascadeStripes[idx].Lock()
	return d.cascadeStripes[idx].Unlock
}

// EnqueueSync coalesces rapid updates for cascadeID (single-slot latest-wins)
// and executes them via a bounded 4-worker pool serialized per cascadeID.
func (d *LiveActivityDispatcher) EnqueueSync(cascadeID string, fn func(ctx context.Context)) {
	if !d.Active() || strings.TrimSpace(cascadeID) == "" || fn == nil {
		return
	}
	d.coalesceMu.Lock()
	d.pendingJobs[cascadeID] = liveActivityQueuedJob{cascadeID: cascadeID, run: fn}
	if !d.coalesceInFlight[cascadeID] && d.coalesceWorkers < liveActivityMaxCoalesceWorkers {
		d.coalesceWorkers++
		go d.runCoalesceWorker()
	}
	d.coalesceMu.Unlock()
}

func (d *LiveActivityDispatcher) runCoalesceWorker() {
	for {
		d.coalesceMu.Lock()
		var picked *liveActivityQueuedJob
		for cid, job := range d.pendingJobs {
			if !d.coalesceInFlight[cid] {
				j := job
				picked = &j
				delete(d.pendingJobs, cid)
				d.coalesceInFlight[cid] = true
				break
			}
		}
		if picked == nil {
			d.coalesceWorkers--
			d.coalesceMu.Unlock()
			return
		}
		d.coalesceMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		picked.run(ctx)
		cancel()

		d.coalesceMu.Lock()
		delete(d.coalesceInFlight, picked.cascadeID)
		d.coalesceMu.Unlock()
	}
}

func (d *LiveActivityDispatcher) pruneStaleLocked(skipCascadeID string, now time.Time) {
	for cid, p := range d.activePool {
		if cid != skipCascadeID && now.Sub(p.lastSeen) > liveActivityMemberTTL {
			delete(d.activePool, cid)
			delete(d.members, cid)
			delete(d.tracks, cid)
			delete(d.latestStates, cid)
		}
	}
	for cid, m := range d.members {
		if cid != skipCascadeID && (now.Sub(m.lastSeen) > liveActivityMemberTTL || d.activePool[cid] == nil) {
			delete(d.members, cid)
			delete(d.latestStates, cid)
		}
	}
	for cid, ts := range d.endedAt {
		if now.Sub(ts) > time.Hour {
			delete(d.endedAt, cid)
			delete(d.endedSnapshots, cid)
		}
	}
}

// reconcileSlotsLocked computes the 4+1 slot assignment with hysteresis:
//   - Enter overflow mode (4 direct + 1 summary card) when activePool >= 6.
//   - Stay in overflow mode while activePool >= 5 (prevents 5<->6 churn).
//   - Exit overflow mode back to pure direct cards when activePool <= 4.
//
// Existing direct-slot holders stay sticky unless evicted for overflow capacity
// or preempted by a higher-priority pending-approval conversation.
func (d *LiveActivityDispatcher) reconcileSlotsLocked(now time.Time) liveActivitySlotDiff {
	var diff liveActivitySlotDiff

	total := len(d.activePool)
	wasOverflow := d.overflowMode
	if !d.overflowMode && total > liveActivityMaxConcurrentCards {
		d.overflowMode = true
		d.overflowStartedAt = now
	} else if d.overflowMode && total <= liveActivityOverflowDirectSlots {
		d.overflowMode = false
		d.overflowStartedAt = time.Time{}
	}

	directLimit := liveActivityMaxConcurrentCards
	if d.overflowMode {
		directLimit = liveActivityOverflowDirectSlots
	}

	// Remove any member no longer in activePool.
	for cid := range d.members {
		if d.activePool[cid] == nil {
			delete(d.members, cid)
			delete(d.latestStates, cid)
		}
	}

	// Helper: pick weakest direct member (non-pending first, then oldest lastSeen).
	pickWeakestDirect := func(allowPending bool) string {
		victimID := ""
		var victimEntry *liveActivityPoolEntry
		for cid := range d.members {
			e := d.activePool[cid]
			if e == nil {
				continue
			}
			if !allowPending && e.pending {
				continue
			}
			if victimID == "" ||
				(victimEntry.pending && !e.pending) ||
				(victimEntry.pending == e.pending && e.lastSeen.Before(victimEntry.lastSeen)) {
				victimID = cid
				victimEntry = e
			}
		}
		return victimID
	}

	// 1. If entering overflow mode reduced directLimit (5 -> 4), demote the weakest direct card into summary.
	for len(d.members) > directLimit {
		vID := pickWeakestDirect(true)
		if vID == "" {
			break
		}
		if e := d.activePool[vID]; e != nil {
			diff.demoted = append(diff.demoted, *e)
		}
		delete(d.members, vID)
		delete(d.tracks, vID)
		delete(d.latestStates, vID)
	}

	// Collect overflow candidates sorted by priority (pending first, then most recently active).
	var candidates []*liveActivityPoolEntry
	for cid, e := range d.activePool {
		if d.members[cid] == nil {
			candidates = append(candidates, e)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].pending != candidates[j].pending {
			return candidates[i].pending
		}
		if !candidates[i].lastSeen.Equal(candidates[j].lastSeen) {
			return candidates[i].lastSeen.After(candidates[j].lastSeen)
		}
		return candidates[i].cascadeID < candidates[j].cascadeID
	})

	// 2. Fill empty direct slots from highest-priority candidates.
	for _, cand := range candidates {
		if len(d.members) < directLimit {
			d.members[cand.cascadeID] = &liveActivityMember{
				pending:  cand.pending,
				lastSeen: cand.lastSeen,
				title:    cand.state.ConversationTitle,
				steps:    cand.state.StepCount,
			}
			d.latestStates[cand.cascadeID] = cand.state
			diff.promoted = append(diff.promoted, *cand)
			continue
		}
		// 3. Preempt oldest non-pending direct card if a pending-approval conversation is waiting in overflow.
		if cand.pending {
			vID := pickWeakestDirect(false)
			if vID == "" {
				continue
			}
			if ve := d.activePool[vID]; ve != nil {
				diff.demoted = append(diff.demoted, *ve)
			}
			delete(d.members, vID)
			delete(d.tracks, vID)
			delete(d.latestStates, vID)

			d.members[cand.cascadeID] = &liveActivityMember{
				pending:  cand.pending,
				lastSeen: cand.lastSeen,
				title:    cand.state.ConversationTitle,
				steps:    cand.state.StepCount,
			}
			d.latestStates[cand.cascadeID] = cand.state
			diff.promoted = append(diff.promoted, *cand)
		}
	}

	// Refresh metadata on remaining direct members.
	for cid, m := range d.members {
		if e := d.activePool[cid]; e != nil {
			m.pending = e.pending
			m.lastSeen = e.lastSeen
			m.title = e.state.ConversationTitle
			m.steps = e.state.StepCount
			d.latestStates[cid] = e.state
		}
	}

	// 4. Build or dismiss the 5th-slot overflow summary card.
	if d.overflowMode {
		var overflowEntries []*liveActivityPoolEntry
		for cid, e := range d.activePool {
			if d.members[cid] == nil {
				overflowEntries = append(overflowEntries, e)
			}
		}
		if len(overflowEntries) > 0 {
			summaryState := buildOverflowSummaryState(overflowEntries, d.overflowStartedAt, now)
			d.latestStates[liveActivityOverflowSummaryID] = summaryState
			delete(d.endedSnapshots, liveActivityOverflowSummaryID)
			delete(d.endedAt, liveActivityOverflowSummaryID)
			diff.summaryUpsert = &summaryState
		} else {
			d.overflowMode = false
			d.overflowStartedAt = time.Time{}
			if wasOverflow {
				delete(d.tracks, liveActivityOverflowSummaryID)
				delete(d.latestStates, liveActivityOverflowSummaryID)
				diff.summaryDismiss = true
			}
		}
	} else if wasOverflow {
		delete(d.tracks, liveActivityOverflowSummaryID)
		delete(d.latestStates, liveActivityOverflowSummaryID)
		diff.summaryDismiss = true
	}

	return diff
}

func buildOverflowSummaryState(overflow []*liveActivityPoolEntry, startedAt, now time.Time) LiveActivityContentState {
	sort.Slice(overflow, func(i, j int) bool {
		if overflow[i].pending != overflow[j].pending {
			return overflow[i].pending
		}
		if !overflow[i].lastSeen.Equal(overflow[j].lastSeen) {
			return overflow[i].lastSeen.After(overflow[j].lastSeen)
		}
		return overflow[i].cascadeID < overflow[j].cascadeID
	})

	pendingCount := 0
	runningTasks := 0
	var parts []string
	for idx, e := range overflow {
		if e.pending {
			pendingCount++
		}
		runningTasks += e.state.RunningTaskCount
		if idx < 3 {
			label := compactLine(e.state.ConversationTitle, 18)
			if label == "" {
				label = "未命名对话"
			}
			if e.pending {
				label += "(待审批)"
			}
			parts = append(parts, label)
		}
	}

	title := fmt.Sprintf("其余 %d 个对话运行中", len(overflow))
	status := "RUNNING"
	if pendingCount > 0 {
		title = fmt.Sprintf("其余 %d 个对话（含 %d 待审批）", len(overflow), pendingCount)
		status = "WAITING_APPROVAL"
	}

	action := strings.Join(parts, "、")
	if len(overflow) > 3 {
		action += fmt.Sprintf(" 等 %d 个对话", len(overflow))
	}
	if action == "" {
		action = "轻点进入 App 查看全部运行中的对话"
	}

	effStart := startedAt
	if effStart.IsZero() {
		effStart = now
	}

	return LiveActivityContentState{
		ConversationTitle: compactLine(title, 40),
		Status:            status,
		StepCount:         len(overflow),
		LatestAction:      compactLine(action, 96),
		RunningTaskCount:  runningTasks,
		HasPendingAction:  pendingCount > 0,
		StartedAt:         float64(effStart.Unix()),
		LastUpdated:       float64(now.Unix()),
	}
}

// SyncState pushes a Live Activity start or update for a running or waiting conversation.
func (d *LiveActivityDispatcher) SyncState(ctx context.Context, cascadeID, title, status string, stepCount int, latestAction string, hasPending bool) {
	d.SyncDetailedState(ctx, cascadeID, title, status, stepCount, latestAction, hasPending, 0, "", "", time.Time{})
}

// SyncDetailedState updates the active conversation pool, reconciles the 4+1
// slot assignment with boundary hysteresis, and delivers throttled APNs pushes.
func (d *LiveActivityDispatcher) SyncDetailedState(
	ctx context.Context,
	cascadeID, title, status string,
	stepCount int,
	latestAction string,
	hasPending bool,
	runningTaskCount int,
	activeTaskTitle string,
	activeTaskCommand string,
	startedAt time.Time,
) {
	if !d.Active() {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" || cascadeID == liveActivityOverflowSummaryID {
		return
	}

	now := d.nowFunc()
	cleanTitle := normalizeLiveActivityTitle(sanitizePushText(title))
	if stepCount < 1 {
		stepCount = 1
	}
	cleanAction := compactLine(sanitizePushText(latestAction), 100)
	if cleanAction == "" {
		if hasPending {
			cleanAction = "需要你确认后继续执行"
		} else {
			cleanAction = "Agent 正在分析并处理任务…"
		}
	}

	unlockSelf := d.lockCascade(cascadeID)

	d.mu.Lock()
	if ended, ok := d.endedAt[cascadeID]; ok && now.Sub(ended) < 3*time.Second {
		d.mu.Unlock()
		unlockSelf()
		return
	}
	d.pruneStaleLocked(cascadeID, now)
	delete(d.endedSnapshots, cascadeID)

	entry, existedInPool := d.activePool[cascadeID]
	if !existedInPool {
		effStart := now
		if !startedAt.IsZero() && startedAt.Before(effStart) {
			effStart = startedAt
		}
		entry = &liveActivityPoolEntry{
			cascadeID: cascadeID,
			firstSeen: effStart,
		}
		d.activePool[cascadeID] = entry
	} else if !startedAt.IsZero() && startedAt.Before(entry.firstSeen) {
		entry.firstSeen = startedAt
	}

	state := LiveActivityContentState{
		ConversationTitle: cleanTitle,
		Status:            status,
		StepCount:         stepCount,
		LatestAction:      cleanAction,
		RunningTaskCount:  runningTaskCount,
		ActiveTaskTitle:   compactLine(sanitizePushText(activeTaskTitle), 44),
		ActiveTaskCommand: compactLine(sanitizePushText(activeTaskCommand), 68),
		HasPendingAction:  hasPending,
		StartedAt:         float64(entry.firstSeen.Unix()),
		LastUpdated:       float64(now.Unix()),
	}
	entry.state = state
	entry.pending = hasPending
	entry.lastSeen = now

	diff := d.reconcileSlotsLocked(now)
	selfIsDirect := d.members[cascadeID] != nil
	d.mu.Unlock()

	if selfIsDirect {
		d.pushCardStateLocked(ctx, cascadeID, state, now, false)
	}
	unlockSelf()

	// Apply slot transitions for other cards outside cascadeID's stripe lock to prevent stripe collisions.
	d.applySlotDiff(ctx, cascadeID, diff, now)
}

func (d *LiveActivityDispatcher) applySlotDiff(ctx context.Context, skipPromoteID string, diff liveActivitySlotDiff, now time.Time) {
	for _, dem := range diff.demoted {
		func(e liveActivityPoolEntry) {
			defer d.lockCascade(e.cascadeID)()
			d.store.ClearStartedForCascade(e.cascadeID)
			d.sendEnd(ctx, e.cascadeID, e.state.ConversationTitle, "COMPLETED", e.state.StepCount, "已收纳至后台汇总卡片", now, time.Second, true)
		}(dem)
	}

	for _, prom := range diff.promoted {
		if prom.cascadeID == skipPromoteID {
			continue
		}
		func(e liveActivityPoolEntry) {
			defer d.lockCascade(e.cascadeID)()
			d.pushCardStateLocked(ctx, e.cascadeID, e.state, now, true)
		}(prom)
	}

	if diff.summaryDismiss {
		func() {
			defer d.lockCascade(liveActivityOverflowSummaryID)()
			d.store.ClearStartedForCascade(liveActivityOverflowSummaryID)
			d.sendEnd(ctx, liveActivityOverflowSummaryID, "其余对话汇总", "COMPLETED", 1, "全部对话已展开展示", now, time.Second, true)
		}()
	} else if diff.summaryUpsert != nil {
		st := *diff.summaryUpsert
		func() {
			defer d.lockCascade(liveActivityOverflowSummaryID)()
			d.pushCardStateLocked(ctx, liveActivityOverflowSummaryID, st, now, true)
		}()
	}
}

// pushCardStateLocked sends a start/update push for cardID. Caller MUST hold lockCascade(cardID).
func (d *LiveActivityDispatcher) pushCardStateLocked(ctx context.Context, cardID string, state LiveActivityContentState, now time.Time, forceCriticalOnChange bool) {
	targets := d.store.ListTargets(cardID, true, now)
	if len(targets) == 0 {
		return
	}
	stateHash := hashLiveActivityState(state)

	d.mu.Lock()
	// Confirm this card is still an active displayed slot before pushing.
	if _, stillActive := d.latestStates[cardID]; !stillActive {
		d.mu.Unlock()
		return
	}
	tr, exists := d.tracks[cardID]
	if !exists {
		tr = &liveActivityTrack{
			lastHashByDevice: make(map[string]string),
			lastSentByDevice: make(map[string]time.Time),
			retryAfter:       make(map[string]time.Time),
			failCount:        make(map[string]int),
			startedAt:        now,
		}
		d.tracks[cardID] = tr
	}
	isCritical := !exists ||
		tr.lastStatus != state.Status ||
		tr.lastPending != state.HasPendingAction ||
		(forceCriticalOnChange && cardID == liveActivityOverflowSummaryID)

	var toSend []LiveActivityTarget
	for _, t := range targets {
		if until, ok := tr.retryAfter[t.DeviceID]; ok && now.Before(until) {
			continue
		}
		if t.IsStart {
			toSend = append(toSend, t)
			continue
		}
		lastSent := tr.lastSentByDevice[t.DeviceID]
		if !isCritical && !lastSent.IsZero() && now.Sub(lastSent) < liveActivityMinRoutineInterval {
			continue
		}
		if tr.lastHashByDevice[t.DeviceID] == stateHash {
			continue
		}
		toSend = append(toSend, t)
	}
	d.mu.Unlock()

	if len(toSend) == 0 {
		return
	}

	priority := 5
	if isCritical {
		priority = 10
	}

	anySucceeded := false
	for _, target := range toSend {
		req := LiveActivityPushRequest{
			Event:        "update",
			Priority:     priority,
			Timestamp:    now.Unix(),
			StaleDate:    now.Add(liveActivityStaleTTL).Unix(),
			ContentState: state,
		}
		if target.IsStart {
			// Mark started BEFORE network call while holding per-cascade lock so no concurrent start can race.
			d.store.MarkStarted(target.DeviceID, cardID, now)
			req.Event = "start"
			req.Priority = 10
			req.AttributesType = liveActivityAttributesType
			req.Attributes = &LiveActivityAttributes{
				ConversationTitle: state.ConversationTitle,
				CascadeID:         cardID,
			}
			req.AlertTitle = state.ConversationTitle
			req.AlertBody = state.LatestAction
			req.InputPushToken = true
		}

		err := d.apns.SendLiveActivity(ctx, target, req)
		if err != nil {
			if target.IsStart {
				d.store.ClearStarted(target.DeviceID, cardID)
			}
			if errors.Is(err, ErrSubscriptionGone) {
				if target.IsStart {
					d.store.ClearPushToStartToken(target.DeviceID, target.Token)
				} else {
					_ = d.store.RemoveActivityToken(target.DeviceID, cardID)
				}
			}
			d.mu.Lock()
			if cur := d.tracks[cardID]; cur != nil {
				delete(cur.lastHashByDevice, target.DeviceID)
				fc := cur.failCount[target.DeviceID] + 1
				cur.failCount[target.DeviceID] = fc
				shift := fc - 1
				if shift > 4 {
					shift = 4
				}
				backoff := liveActivityFailBaseBackoff * time.Duration(1<<shift)
				if backoff > liveActivityFailMaxBackoff {
					backoff = liveActivityFailMaxBackoff
				}
				cur.retryAfter[target.DeviceID] = now.Add(backoff)
			}
			d.mu.Unlock()
			log.Printf("[apns-la] %s failed for %s (%s): %v", req.Event, target.Label, cardID, err)
			continue
		}

		anySucceeded = true
		if liveActivityDebugEnabled() {
			log.Printf("[apns-la] %s OK -> %s (cascade=%s step=%d status=%s)", req.Event, target.Label, cardID, state.StepCount, state.Status)
		}
		d.mu.Lock()
		if cur := d.tracks[cardID]; cur != nil {
			cur.lastHashByDevice[target.DeviceID] = stateHash
			cur.lastSentByDevice[target.DeviceID] = now
			delete(cur.failCount, target.DeviceID)
			delete(cur.retryAfter, target.DeviceID)
		}
		d.mu.Unlock()
	}

	if anySucceeded {
		d.mu.Lock()
		if cur := d.tracks[cardID]; cur != nil {
			cur.lastStatus = state.Status
			cur.lastPending = state.HasPendingAction
		}
		d.mu.Unlock()
	}
}

// EndSession transitions a Live Activity to COMPLETED/FAILED/CANCELLED.
// Dynamic Island collapses immediately while the Lock Screen card remains
// visible for liveActivityEndRetention (10 minutes) so users don't miss completion.
func (d *LiveActivityDispatcher) EndSession(ctx context.Context, cascadeID, title, finalStatus string, stepCount int) {
	d.EndSessionWithSummary(ctx, cascadeID, title, finalStatus, stepCount, "", liveActivityEndRetention)
}

// EndSessionImmediate ends an active Live Activity immediately (e.g. archived/deleted).
func (d *LiveActivityDispatcher) EndSessionImmediate(ctx context.Context, cascadeID, title, finalStatus string, stepCount int) {
	d.EndSessionWithSummary(ctx, cascadeID, title, finalStatus, stepCount, "", time.Second)
}

// EndSessionWithSummary ends cascadeID's Live Activity with an optional summary
// text and custom Lock Screen retention duration.
func (d *LiveActivityDispatcher) EndSessionWithSummary(ctx context.Context, cascadeID, title, finalStatus string, stepCount int, summary string, retention time.Duration) {
	if !d.Active() {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}

	// Drop any queued running update so it cannot execute after end.
	d.coalesceMu.Lock()
	delete(d.pendingJobs, cascadeID)
	d.coalesceMu.Unlock()

	unlockSelf := d.lockCascade(cascadeID)

	now := d.nowFunc()
	d.mu.Lock()
	wasDirect := d.members[cascadeID] != nil || d.tracks[cascadeID] != nil || cascadeID == liveActivityTestCascadeID
	delete(d.tracks, cascadeID)
	delete(d.members, cascadeID)
	delete(d.activePool, cascadeID)
	delete(d.latestStates, cascadeID)
	d.endedAt[cascadeID] = now
	if wasDirect {
		d.endedSnapshots[cascadeID] = liveActivityEndedSnapshot{
			title:       title,
			finalStatus: finalStatus,
			stepCount:   stepCount,
			summary:     summary,
			retention:   retention,
			endedAt:     now,
		}
	}
	var diff liveActivitySlotDiff
	if cascadeID != liveActivityTestCascadeID && cascadeID != liveActivityOverflowSummaryID {
		diff = d.reconcileSlotsLocked(now)
	}
	d.mu.Unlock()

	d.store.ClearStartedForCascade(cascadeID)
	if wasDirect {
		d.sendEnd(ctx, cascadeID, title, finalStatus, stepCount, summary, now, retention, false)
	}
	unlockSelf()

	if cascadeID != liveActivityTestCascadeID && cascadeID != liveActivityOverflowSummaryID {
		d.applySlotDiff(ctx, "", diff, now)
	}
}

// OnActivityTokenRegistered reconciles a newly reported per-activity update token.
// If the conversation already finished while iOS was reporting its token (common for
// short runs or preview tests), this immediately delivers the pending "end" event;
// if it is still active with newer state, it immediately catches up the card.
func (d *LiveActivityDispatcher) OnActivityTokenRegistered(ctx context.Context, deviceID, cascadeID string) {
	if !d.Active() {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	deviceID = sanitizeDeviceID(deviceID)
	if cascadeID == "" || deviceID == "" {
		return
	}

	defer d.lockCascade(cascadeID)()

	now := d.nowFunc()
	d.mu.Lock()
	endedSnap, hasEnded := d.endedSnapshots[cascadeID]
	latestState, hasLatest := d.latestStates[cascadeID]
	var prevHash string
	if tr := d.tracks[cascadeID]; tr != nil {
		prevHash = tr.lastHashByDevice[deviceID]
	}
	d.mu.Unlock()

	if hasEnded && now.Sub(endedSnap.endedAt) < 15*time.Minute {
		d.sendEnd(ctx, cascadeID, endedSnap.title, endedSnap.finalStatus, endedSnap.stepCount, endedSnap.summary, now, endedSnap.retention, false)
		return
	}

	if hasLatest {
		stateHash := hashLiveActivityState(latestState)
		if stateHash == prevHash {
			return
		}
		targets := d.store.ListTargets(cascadeID, false, now)
		for _, target := range targets {
			if target.DeviceID != deviceID {
				continue
			}
			latestState.LastUpdated = float64(now.Unix())
			req := LiveActivityPushRequest{
				Event:        "update",
				Priority:     10,
				Timestamp:    now.Unix(),
				StaleDate:    now.Add(liveActivityStaleTTL).Unix(),
				ContentState: latestState,
			}
			if err := d.apns.SendLiveActivity(ctx, target, req); err == nil {
				d.mu.Lock()
				if tr := d.tracks[cascadeID]; tr != nil {
					tr.lastHashByDevice[deviceID] = stateHash
					tr.lastSentByDevice[deviceID] = now
				}
				d.mu.Unlock()
			}
		}
	}
}

func (d *LiveActivityDispatcher) sendEnd(ctx context.Context, cascadeID, title, finalStatus string, stepCount int, summary string, now time.Time, dismissDelay time.Duration, quiet bool) {
	targets := d.store.ListTargets(cascadeID, false, now)
	if len(targets) == 0 {
		return
	}
	cleanTitle := normalizeLiveActivityTitle(sanitizePushText(title))
	if stepCount < 1 {
		stepCount = 1
	}
	action := compactLine(sanitizePushText(summary), 96)
	if quiet {
		action = "已切换至优先待处理会话"
	} else if action == "" {
		switch finalStatus {
		case "FAILED":
			action = "执行遇到错误，轻点查看"
		case "CANCELLED":
			action = "任务已停止"
		default:
			action = "任务已完成，轻点查看结果"
		}
	}

	if dismissDelay < time.Second {
		dismissDelay = time.Second
	}

	state := LiveActivityContentState{
		ConversationTitle: cleanTitle,
		Status:            finalStatus,
		StepCount:         stepCount,
		LatestAction:      action,
		HasPendingAction:  false,
		LastUpdated:       float64(now.Unix()),
	}
	req := LiveActivityPushRequest{
		Event:         "end",
		Priority:      10,
		Timestamp:     now.Unix(),
		DismissalDate: now.Add(dismissDelay).Unix(),
		ContentState:  state,
	}
	for _, target := range targets {
		if err := d.apns.SendLiveActivity(ctx, target, req); err != nil {
			log.Printf("[apns-la] end failed for %s (%s): %v", target.Label, cascadeID, err)
			if errors.Is(err, ErrSubscriptionGone) {
				_ = d.store.RemoveActivityToken(target.DeviceID, cascadeID)
			}
		} else {
			if liveActivityDebugEnabled() {
				log.Printf("[apns-la] end OK -> %s (cascade=%s status=%s)", target.Label, cascadeID, finalStatus)
			}
			_ = d.store.RemoveActivityToken(target.DeviceID, cascadeID)
		}
	}
}

// LiveActivityActiveSnapshot is returned by GET /__agy/api/push/apns/live-activity/active
// so the iOS app can locally start/update Live Activities when foregrounded or
// transitioning to background (where iOS ignores APNs Push-to-Start).
type LiveActivityActiveSnapshot struct {
	CascadeID string                   `json:"cascadeId"`
	State     LiveActivityContentState `json:"state"`
}

// ActiveSnapshots returns the exact displayed cards (up to 5 independent cards,
// or 4 independent cards + 1 overflow summary card when 6+ conversations run),
// ordered with pending-approval sessions first, summary card last.
func (d *LiveActivityDispatcher) ActiveSnapshots() []LiveActivityActiveSnapshot {
	if d == nil {
		return nil
	}
	now := d.nowFunc()
	d.mu.Lock()
	d.pruneStaleLocked("", now)
	out := make([]LiveActivityActiveSnapshot, 0, len(d.latestStates))
	for cid, st := range d.latestStates {
		out = append(out, LiveActivityActiveSnapshot{
			CascadeID: cid,
			State:     st,
		})
	}
	d.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		iSum := out[i].CascadeID == liveActivityOverflowSummaryID
		jSum := out[j].CascadeID == liveActivityOverflowSummaryID
		if iSum != jSum {
			return !iSum // always put overflow summary card in the 5th slot
		}
		if out[i].State.HasPendingAction != out[j].State.HasPendingAction {
			return out[i].State.HasPendingAction
		}
		return out[i].State.LastUpdated > out[j].State.LastUpdated
	})
	return out
}

// SendTest pushes a single deduplicated Push-to-Start preview card using a fixed
// cascade ID ("la-test-preview"), replacing any previous preview card and
// scheduling one automatic completion after 12 seconds.
func (d *LiveActivityDispatcher) SendTest(ctx context.Context, deviceID string) (int, error) {
	if d == nil || d.apns == nil || !d.apns.Configured() {
		return 0, errors.New("服务端尚未配置 APNs .p8 推送密钥")
	}
	targets := d.store.ListStartDevices(deviceID)
	if len(targets) == 0 {
		return 0, errors.New("未收到设备的灵动岛远程启动令牌（需要 iOS 17.2+ 真机且开启实时活动）")
	}

	seq := d.testSeq.Add(1)

	// Immediately dismiss any previous test preview card so repeated taps never stack duplicates.
	d.EndSessionWithSummary(ctx, liveActivityTestCascadeID, "Antigravity 灵动岛测试", "COMPLETED", 3, "正在刷新测试卡片…", time.Second)

	// Clear the ended snapshot so the freshly started preview card is not ended immediately when its new token arrives.
	d.mu.Lock()
	delete(d.endedSnapshots, liveActivityTestCascadeID)
	delete(d.endedAt, liveActivityTestCascadeID)
	d.mu.Unlock()

	now := d.nowFunc()
	state := LiveActivityContentState{
		ConversationTitle: "Antigravity 灵动岛测试",
		Status:            "RUNNING",
		StepCount:         3,
		LatestAction:      "2/3 · 已连接 Mac 服务端，实时进度同步正常",
		RunningTaskCount:  1,
		ActiveTaskTitle:   "验证实时状态推送",
		ActiveTaskCommand: "go test ./internal/webpush/...",
		HasPendingAction:  false,
		StartedAt:         float64(now.Unix()),
		LastUpdated:       float64(now.Unix()),
	}
	req := LiveActivityPushRequest{
		Event:          "start",
		Priority:       10,
		Timestamp:      now.Unix(),
		StaleDate:      now.Add(5 * time.Minute).Unix(),
		AttributesType: liveActivityAttributesType,
		Attributes: &LiveActivityAttributes{
			ConversationTitle: state.ConversationTitle,
			CascadeID:         liveActivityTestCascadeID,
		},
		ContentState:   state,
		AlertTitle:     state.ConversationTitle,
		AlertBody:      state.LatestAction,
		InputPushToken: true,
	}
	sent := 0
	var lastErr error
	for _, target := range targets {
		if err := d.apns.SendLiveActivity(ctx, target, req); err != nil {
			lastErr = err
			if errors.Is(err, ErrSubscriptionGone) {
				d.store.ClearPushToStartToken(target.DeviceID, target.Token)
			}
		} else {
			sent++
		}
	}
	if sent == 0 && lastErr != nil {
		return 0, lastErr
	}

	// Automatically transition the preview card to COMPLETED after 12s (stays 15s on Lock Screen),
	// guarded by testSeq so rapid re-tests never trigger premature end.
	go func(expectedSeq int64) {
		time.Sleep(12 * time.Second)
		if d.testSeq.Load() != expectedSeq {
			return
		}
		endCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		d.EndSessionWithSummary(
			endCtx,
			liveActivityTestCascadeID,
			"Antigravity 灵动岛测试",
			"COMPLETED",
			3,
			"测试完成，实际任务完成后锁屏卡片会保留 10 分钟",
			liveActivityTestEndRetention,
		)
	}(seq)

	return sent, nil
}

func normalizeLiveActivityTitle(raw string) string {
	t := compactLine(raw, 40)
	if t == "" {
		return "Antigravity Agent"
	}
	return t
}

func hashLiveActivityState(s LiveActivityContentState) string {
	s.LastUpdated = 0
	s.StartedAt = 0
	b, _ := json.Marshal(s)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}
