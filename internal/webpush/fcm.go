package webpush

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	FCMRegisterPath   = "/__agy/api/push/fcm/register"
	FCMUnregisterPath = "/__agy/api/push/fcm/unregister"
	FCMTestPath       = "/__agy/api/push/fcm/test"

	fcmDefaultTokenURL = "https://oauth2.googleapis.com/token"
	fcmDefaultSendBase = "https://fcm.googleapis.com"
	fcmScope           = "https://www.googleapis.com/auth/firebase.messaging"

	// fcmTokenRefreshSkew refreshes the cached OAuth2 access token this long
	// before Google says it expires.
	fcmTokenRefreshSkew = 2 * time.Minute
	// fcmStatusMinInterval throttles same-status (RUNNING) updates per conversation.
	fcmStatusMinInterval = 15 * time.Second

	FCMTypeAlert  = "alert"
	FCMTypeStatus = "status"
)

// FCMConfig configures Firebase Cloud Messaging HTTP v1 delivery for the
// native Android app. Loaded from ~/.agy-remote/fcm.json and AGY_FCM_* env.
//
// fcm.json may either point at a service account file:
//
//	{"serviceAccountPath": "~/.agy-remote/fcm-service-account.json", "projectId": "my-project"}
//
// or be the downloaded service account JSON itself ("type": "service_account").
type FCMConfig struct {
	ServiceAccountPath string `json:"serviceAccountPath,omitempty"`
	ProjectID          string `json:"projectId,omitempty"`
	Disabled           bool   `json:"disabled,omitempty"`
}

// fcmServiceAccount is the subset of a Google service account key we need.
type fcmServiceAccount struct {
	Type         string `json:"type"`
	ProjectID    string `json:"project_id"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	ClientEmail  string `json:"client_email"`
	TokenURI     string `json:"token_uri"`
}

// FCMDevice is a registered native Android app FCM registration token.
type FCMDevice struct {
	Token     string `json:"token"`
	Platform  string `json:"platform"`
	Label     string `json:"label,omitempty"`
	UpdatedAt int64  `json:"updatedAt"`
}

// FCMStore persists registered Android FCM tokens (same format as APNSStore).
type FCMStore struct {
	path    string
	mu      sync.RWMutex
	devices map[string]FCMDevice
}

// NewFCMStore loads or initializes the FCM device token store at path.
func NewFCMStore(path string) (*FCMStore, error) {
	s := &FCMStore{path: path, devices: make(map[string]FCMDevice)}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var list []FCMDevice
	if err := json.Unmarshal(data, &list); err == nil {
		for _, d := range list {
			if tok, ok := sanitizeFCMToken(d.Token); ok {
				d.Token = tok
				if d.Platform == "" {
					d.Platform = "android"
				}
				s.devices[tok] = d
			}
		}
	}
	return s, nil
}

// sanitizeFCMToken accepts FCM registration tokens (typically ~150-250 chars of
// [A-Za-z0-9_:-.]).
func sanitizeFCMToken(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 20 || len(s) > 4096 {
		return "", false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '_' || c == '-' || c == ':' || c == '.':
		default:
			return "", false
		}
	}
	return s, true
}

func (s *FCMStore) saveLocked() error {
	list := make([]FCMDevice, 0, len(s.devices))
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

// Upsert stores or updates a registered Android FCM token.
func (s *FCMStore) Upsert(dev FCMDevice) error {
	tok, ok := sanitizeFCMToken(dev.Token)
	if !ok {
		return errors.New("设备推送令牌格式无效")
	}
	dev.Token = tok
	if dev.Platform == "" {
		dev.Platform = "android"
	}
	if dev.UpdatedAt == 0 {
		dev.UpdatedAt = time.Now().Unix()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.devices[tok] = dev
	return s.saveLocked()
}

// Remove deletes a token from the store.
func (s *FCMStore) Remove(token string) error {
	tok, ok := sanitizeFCMToken(token)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.devices[tok]; !exists {
		return nil
	}
	delete(s.devices, tok)
	return s.saveLocked()
}

// Get returns a single registered device.
func (s *FCMStore) Get(token string) (FCMDevice, bool) {
	tok, ok := sanitizeFCMToken(token)
	if !ok {
		return FCMDevice{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, exists := s.devices[tok]
	return d, exists
}

// List returns all registered devices.
func (s *FCMStore) List() []FCMDevice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FCMDevice, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, d)
	}
	return out
}

// Count returns the number of registered devices.
func (s *FCMStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.devices)
}

// FCMStatusUpdate mirrors the iOS Live Activity content state for Android's
// persistent (ongoing) status notification.
type FCMStatusUpdate struct {
	CascadeID         string
	ConversationTitle string
	Status            string // RUNNING | WAITING_APPROVAL | COMPLETED | FAILED | CANCELLED
	StepCount         int
	LatestAction      string
	HasPendingAction  bool
}

func isTerminalFCMStatus(status string) bool {
	switch status {
	case "COMPLETED", "FAILED", "CANCELLED":
		return true
	}
	return false
}

type fcmStatusMemo struct {
	status string
	hash   string
	at     time.Time
}

// fcmMessage is one FCM HTTP v1 message (data-only, Android config).
type fcmMessage struct {
	Token   string            `json:"token"`
	Data    map[string]string `json:"data"`
	Android *fcmAndroidConfig `json:"android,omitempty"`
}

type fcmAndroidConfig struct {
	Priority    string `json:"priority,omitempty"` // "HIGH" | "NORMAL"
	TTL         string `json:"ttl,omitempty"`      // e.g. "600s"
	CollapseKey string `json:"collapse_key,omitempty"`
}

// FCMSender delivers data messages to the native Android app via FCM HTTP v1.
type FCMSender struct {
	cfg       FCMConfig
	sa        *fcmServiceAccount
	key       *rsa.PrivateKey
	projectID string
	store     *FCMStore
	client    *http.Client

	tokenURL string // OAuth2 token endpoint (overridable in tests)
	sendBase string // FCM API base (overridable in tests)
	now      func() time.Time

	tokMu     sync.Mutex
	accessTok string
	accessExp time.Time

	statusMu   sync.Mutex
	lastStatus map[string]fcmStatusMemo
}

// LoadFCMConfig reads fcm.json plus AGY_FCM_* overrides and resolves the
// service account. Returns (cfg, nil, nil) when FCM is not configured.
//
// Env: AGY_FCM_SERVICE_ACCOUNT_PATH (alias AGY_FCM_CREDENTIALS),
// AGY_FCM_PROJECT_ID, AGY_FCM_DISABLED=1.
func LoadFCMConfig(configPath string) (FCMConfig, *fcmServiceAccount, error) {
	var cfg FCMConfig
	var inline *fcmServiceAccount
	if raw, err := os.ReadFile(configPath); err == nil {
		_ = json.Unmarshal(raw, &cfg)
		var sa fcmServiceAccount
		if json.Unmarshal(raw, &sa) == nil && sa.Type == "service_account" && sa.PrivateKey != "" {
			inline = &sa
		}
	}
	if v := strings.TrimSpace(os.Getenv("AGY_FCM_SERVICE_ACCOUNT_PATH")); v != "" {
		cfg.ServiceAccountPath = v
		inline = nil
	} else if v := strings.TrimSpace(os.Getenv("AGY_FCM_CREDENTIALS")); v != "" {
		cfg.ServiceAccountPath = v
		inline = nil
	}
	if v := strings.TrimSpace(os.Getenv("AGY_FCM_PROJECT_ID")); v != "" {
		cfg.ProjectID = v
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_FCM_DISABLED"))); v == "1" || v == "true" || v == "yes" {
		cfg.Disabled = true
	}
	if cfg.Disabled {
		return cfg, nil, nil
	}
	sa := inline
	if sa == nil && cfg.ServiceAccountPath != "" {
		raw, err := os.ReadFile(expandHomePath(cfg.ServiceAccountPath))
		if err != nil {
			return cfg, nil, fmt.Errorf("read FCM service account: %w", err)
		}
		var parsed fcmServiceAccount
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return cfg, nil, fmt.Errorf("parse FCM service account: %w", err)
		}
		sa = &parsed
	}
	if sa == nil {
		return cfg, nil, nil
	}
	if sa.ClientEmail == "" || sa.PrivateKey == "" {
		return cfg, nil, errors.New("FCM service account is missing client_email or private_key")
	}
	if cfg.ProjectID == "" {
		cfg.ProjectID = sa.ProjectID
	}
	if cfg.ProjectID == "" {
		return cfg, nil, errors.New("FCM projectId is unknown (set projectId in fcm.json or AGY_FCM_PROJECT_ID)")
	}
	return cfg, sa, nil
}

// LoadFCMFromEnvOrFile builds an FCMSender. It always returns a store-backed
// sender (Configured()==false when credentials are absent or invalid) so
// Android registrations persist before fcm.json is in place; a non-nil error
// describes invalid credentials and should be logged as a warning.
func LoadFCMFromEnvOrFile(configPath, devicesPath string) (*FCMSender, error) {
	store, err := NewFCMStore(devicesPath)
	if err != nil {
		return nil, err
	}
	cfg, sa, cerr := LoadFCMConfig(configPath)
	if cerr != nil || sa == nil {
		return &FCMSender{cfg: cfg, store: store, lastStatus: map[string]fcmStatusMemo{}}, cerr
	}
	s, nerr := NewFCMSender(cfg, sa, store)
	if nerr != nil {
		return &FCMSender{cfg: cfg, store: store, lastStatus: map[string]fcmStatusMemo{}}, nerr
	}
	return s, nil
}

// NewFCMSender parses the service account private key and builds the sender.
func NewFCMSender(cfg FCMConfig, sa *fcmServiceAccount, store *FCMStore) (*FCMSender, error) {
	if sa == nil {
		return nil, errors.New("FCM service account is nil")
	}
	key, err := parseRSAPrivateKey([]byte(sa.PrivateKey))
	if err != nil {
		return nil, err
	}
	projectID := cfg.ProjectID
	if projectID == "" {
		projectID = sa.ProjectID
	}
	tokenURL := strings.TrimSpace(sa.TokenURI)
	if tokenURL == "" {
		tokenURL = fcmDefaultTokenURL
	}
	return &FCMSender{
		cfg:        cfg,
		sa:         sa,
		key:        key,
		projectID:  projectID,
		store:      store,
		client:     &http.Client{Timeout: 15 * time.Second},
		tokenURL:   tokenURL,
		sendBase:   fcmDefaultSendBase,
		lastStatus: map[string]fcmStatusMemo{},
	}, nil
}

func parseRSAPrivateKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("invalid PEM private_key in FCM service account")
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if k, ok := parsed.(*rsa.PrivateKey); ok {
			return k, nil
		}
		return nil, errors.New("FCM service account key is not RSA")
	}
	k, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse FCM service account key: %w", err)
	}
	return k, nil
}

// Configured reports whether FCM credentials are loaded.
func (f *FCMSender) Configured() bool {
	return f != nil && f.key != nil && f.sa != nil && f.projectID != "" && !f.cfg.Disabled
}

// Store returns the underlying Android token store.
func (f *FCMSender) Store() *FCMStore {
	if f == nil {
		return nil
	}
	return f.store
}

func (f *FCMSender) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now()
}

// accessToken returns a cached OAuth2 access token, exchanging a signed
// service account JWT (RFC 7523 jwt-bearer grant) when missing or near expiry.
func (f *FCMSender) accessToken(ctx context.Context) (string, error) {
	f.tokMu.Lock()
	defer f.tokMu.Unlock()
	now := f.clock()
	if f.accessTok != "" && now.Add(fcmTokenRefreshSkew).Before(f.accessExp) {
		return f.accessTok, nil
	}
	assertion, err := f.signAssertion(now)
	if err != nil {
		return "", err
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := f.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("FCM OAuth2 token request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("FCM OAuth2 token HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil || tr.AccessToken == "" {
		return "", errors.New("FCM OAuth2 token response missing access_token")
	}
	if tr.ExpiresIn <= 0 {
		tr.ExpiresIn = 3600
	}
	f.accessTok = tr.AccessToken
	f.accessExp = now.Add(time.Duration(tr.ExpiresIn) * time.Second)
	return f.accessTok, nil
}

func (f *FCMSender) invalidateAccessToken() {
	f.tokMu.Lock()
	f.accessTok = ""
	f.accessExp = time.Time{}
	f.tokMu.Unlock()
}

func (f *FCMSender) signAssertion(now time.Time) (string, error) {
	hdr := map[string]string{"alg": "RS256", "typ": "JWT"}
	if f.sa.PrivateKeyID != "" {
		hdr["kid"] = f.sa.PrivateKeyID
	}
	hdrJSON, _ := json.Marshal(hdr)
	claimsJSON, _ := json.Marshal(map[string]any{
		"iss":   f.sa.ClientEmail,
		"sub":   f.sa.ClientEmail,
		"scope": fcmScope,
		"aud":   f.tokenURL,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// fcmIsGone reports whether an FCM v1 error response means the token is dead.
func fcmIsGone(status int, body []byte) bool {
	if status == http.StatusNotFound {
		return true
	}
	var parsed struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return false
	}
	for _, d := range parsed.Error.Details {
		if d.ErrorCode == "UNREGISTERED" || d.ErrorCode == "SENDER_ID_MISMATCH" {
			return true
		}
	}
	if parsed.Error.Status == "INVALID_ARGUMENT" && strings.Contains(strings.ToLower(parsed.Error.Message), "registration token") {
		return true
	}
	return false
}

// sendMessage posts one message; returns ErrSubscriptionGone for dead tokens.
func (f *FCMSender) sendMessage(ctx context.Context, msg fcmMessage) error {
	if !f.Configured() {
		return errors.New("服务端尚未配置 FCM 服务账号（请配置 ~/.agy-remote/fcm.json）")
	}
	raw, err := json.Marshal(map[string]any{"message": msg})
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(f.sendBase, "/") + "/v1/projects/" + url.PathEscape(f.projectID) + "/messages:send"
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := f.accessToken(ctx)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		resp, err := f.client.Do(req)
		if err != nil {
			return err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			f.invalidateAccessToken()
			continue
		}
		if fcmIsGone(resp.StatusCode, body) {
			return ErrSubscriptionGone
		}
		return fmt.Errorf("FCM HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return errors.New("FCM authorization failed")
}

func conversationIDFromURL(u string) string {
	if strings.HasPrefix(u, "/c/") {
		id := strings.TrimPrefix(u, "/c/")
		if i := strings.IndexAny(id, "/?#"); i >= 0 {
			id = id[:i]
		}
		return id
	}
	return ""
}

// buildFCMAlertMessage converts a Notification into an Android data message.
func (f *FCMSender) buildFCMAlertMessage(token string, note Notification) fcmMessage {
	title := strings.TrimSpace(note.Title)
	if title == "" {
		title = "Antigravity"
	}
	body := strings.TrimSpace(note.Body)
	if body == "" {
		body = "有新动态"
	}
	cid := strings.TrimSpace(note.CascadeID)
	urlPath := strings.TrimSpace(note.URL)
	if urlPath == "" || !strings.HasPrefix(urlPath, "/") || strings.HasPrefix(urlPath, "//") {
		urlPath = conversationURL(cid)
	}
	if cid == "" {
		cid = conversationIDFromURL(urlPath)
	}
	data := map[string]string{
		"type":           FCMTypeAlert,
		"title":          title,
		"body":           body,
		"url":            urlPath,
		"conversationId": cid,
		"tag":            note.Tag,
		"sentAt":         strconv.FormatInt(f.clock().UnixMilli(), 10),
	}
	if lvl := strings.TrimSpace(note.InterruptionLevel); lvl != "" {
		data["interruptionLevel"] = lvl
	}
	if st := strings.TrimSpace(note.Status); st != "" {
		data["status"] = st
	}
	android := &fcmAndroidConfig{Priority: "HIGH", TTL: "86400s"}
	if cid != "" {
		android.CollapseKey = "cascade-" + cid
	}
	return fcmMessage{Token: token, Data: data, Android: android}
}

// buildFCMStatusMessage converts a status update into an Android data message.
func (f *FCMSender) buildFCMStatusMessage(token string, u FCMStatusUpdate) fcmMessage {
	data := map[string]string{
		"type":              FCMTypeStatus,
		"conversationId":    u.CascadeID,
		"url":               conversationURL(u.CascadeID),
		"conversationTitle": compactLine(sanitizePushText(u.ConversationTitle), 60),
		"status":            u.Status,
		"stepCount":         strconv.Itoa(u.StepCount),
		"latestAction":      compactLine(sanitizePushText(u.LatestAction), 120),
		"hasPendingAction":  strconv.FormatBool(u.HasPendingAction),
		"sentAt":            strconv.FormatInt(f.clock().UnixMilli(), 10),
	}
	priority := "NORMAL"
	if u.Status == "WAITING_APPROVAL" || isTerminalFCMStatus(u.Status) {
		priority = "HIGH"
	}
	return fcmMessage{Token: token, Data: data, Android: &fcmAndroidConfig{
		Priority:    priority,
		TTL:         "600s",
		CollapseKey: "status-" + u.CascadeID,
	}}
}

// fanOut sends build(token) to every device, pruning dead tokens.
func (f *FCMSender) fanOut(ctx context.Context, build func(token string) fcmMessage) (sent int, lastErr error) {
	if f == nil || f.store == nil || !f.Configured() {
		return 0, nil
	}
	devices := f.store.List()
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, dev := range devices {
		wg.Add(1)
		go func(dev FCMDevice) {
			defer wg.Done()
			err := f.sendMessage(ctx, build(dev.Token))
			if err == nil {
				mu.Lock()
				sent++
				mu.Unlock()
				return
			}
			if errors.Is(err, ErrSubscriptionGone) {
				_ = f.store.Remove(dev.Token)
				return
			}
			mu.Lock()
			lastErr = err
			mu.Unlock()
			log.Printf("[fcm] send to %s failed: %v", dev.Label, err)
		}(dev)
	}
	wg.Wait()
	return sent, lastErr
}

// Broadcast delivers an alert data message to all registered Android devices.
func (f *FCMSender) Broadcast(ctx context.Context, note Notification) (int, error) {
	if f == nil {
		return 0, nil
	}
	return f.fanOut(ctx, func(tok string) fcmMessage { return f.buildFCMAlertMessage(tok, note) })
}

// SendToToken delivers an alert to a single registered Android device.
func (f *FCMSender) SendToToken(ctx context.Context, token string, note Notification) error {
	if f == nil || !f.Configured() {
		return errors.New("服务端尚未配置 FCM 服务账号（请配置 ~/.agy-remote/fcm.json）")
	}
	dev, ok := f.store.Get(token)
	if !ok {
		return errors.New("当前安卓设备尚未完成推送注册")
	}
	err := f.sendMessage(ctx, f.buildFCMAlertMessage(dev.Token, note))
	if errors.Is(err, ErrSubscriptionGone) {
		_ = f.store.Remove(dev.Token)
		return errors.New("当前设备推送令牌已失效，请重新打开 App")
	}
	return err
}

// shouldSendStatus applies per-conversation dedupe/throttling: status changes
// and terminal states go out immediately (once), same-status content updates
// at most every fcmStatusMinInterval.
func (f *FCMSender) shouldSendStatus(u FCMStatusUpdate) bool {
	now := f.clock()
	hash := fmt.Sprintf("%s|%d|%s|%t|%s", u.Status, u.StepCount, u.LatestAction, u.HasPendingAction, u.ConversationTitle)
	f.statusMu.Lock()
	defer f.statusMu.Unlock()
	if f.lastStatus == nil {
		f.lastStatus = map[string]fcmStatusMemo{}
	}
	prev, ok := f.lastStatus[u.CascadeID]
	send := false
	switch {
	case !ok || prev.status != u.Status:
		send = true
	case isTerminalFCMStatus(u.Status):
		send = false
	case prev.hash != hash && now.Sub(prev.at) >= fcmStatusMinInterval:
		send = true
	}
	if !send {
		return false
	}
	f.lastStatus[u.CascadeID] = fcmStatusMemo{status: u.Status, hash: hash, at: now}
	if len(f.lastStatus) > 256 {
		for k, v := range f.lastStatus {
			if now.Sub(v.at) > time.Hour {
				delete(f.lastStatus, k)
			}
		}
	}
	return true
}

// PushStatus sends an ongoing-status data message to every Android device,
// throttled per conversation. Returns (0, nil) when skipped.
func (f *FCMSender) PushStatus(ctx context.Context, u FCMStatusUpdate) (int, error) {
	if f == nil || !f.Configured() || f.store == nil || f.store.Count() == 0 {
		return 0, nil
	}
	u.CascadeID = strings.TrimSpace(u.CascadeID)
	if u.CascadeID == "" || u.Status == "" {
		return 0, nil
	}
	if !f.shouldSendStatus(u) {
		return 0, nil
	}
	return f.fanOut(ctx, func(tok string) fcmMessage { return f.buildFCMStatusMessage(tok, u) })
}
