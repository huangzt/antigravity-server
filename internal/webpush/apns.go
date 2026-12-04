package webpush

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	APNSRegisterPath   = "/__agy/api/push/apns/register"
	APNSUnregisterPath = "/__agy/api/push/apns/unregister"
	APNSTestPath       = "/__agy/api/push/apns/test"

	apnsProdHost    = "https://api.push.apple.com"
	apnsSandboxHost = "https://api.sandbox.push.apple.com"
	apnsTokenTTL    = 50 * time.Minute
)

// APNSConfig configures native Apple Push Notification service delivery using
// an Apple Developer .p8 AuthKey (ES256 token-based authentication).
type APNSConfig struct {
	KeyPath  string `json:"keyPath"`
	KeyID    string `json:"keyId"`
	TeamID   string `json:"teamId"`
	BundleID string `json:"bundleId"`
	Sandbox  bool   `json:"sandbox,omitempty"`
}

// APNSDevice is a registered native iOS app device token.
type APNSDevice struct {
	Token     string `json:"token"`
	Sandbox   bool   `json:"sandbox"`
	Label     string `json:"label,omitempty"`
	UpdatedAt int64  `json:"updatedAt"`
}

// APNSStore persists registered native iOS APNs device tokens.
type APNSStore struct {
	path    string
	mu      sync.RWMutex
	devices map[string]APNSDevice
}

// NewAPNSStore loads or initializes the APNs device token store at path.
func NewAPNSStore(path string) (*APNSStore, error) {
	s := &APNSStore{
		path:    path,
		devices: make(map[string]APNSDevice),
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var list []APNSDevice
	if err := json.Unmarshal(data, &list); err == nil {
		for _, d := range list {
			if tok, ok := sanitizeAPNSToken(d.Token); ok {
				d.Token = tok
				s.devices[tok] = d
			}
		}
	}
	return s, nil
}

func sanitizeAPNSToken(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.NewReplacer(" ", "", "<", "", ">", "", "-", "").Replace(s)
	if len(s) < 32 || len(s) > 256 || len(s)%2 != 0 {
		return "", false
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", false
	}
	return s, true
}

func (s *APNSStore) saveLocked() error {
	list := make([]APNSDevice, 0, len(s.devices))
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

// Upsert stores or updates a registered iOS APNs device token.
func (s *APNSStore) Upsert(dev APNSDevice) error {
	tok, ok := sanitizeAPNSToken(dev.Token)
	if !ok {
		return errors.New("设备推送令牌格式无效")
	}
	dev.Token = tok
	if dev.UpdatedAt == 0 {
		dev.UpdatedAt = time.Now().Unix()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.devices[tok] = dev
	return s.saveLocked()
}

// Remove deletes a device token from the store.
func (s *APNSStore) Remove(token string) error {
	tok, ok := sanitizeAPNSToken(token)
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

// Get returns a single registered APNs device.
func (s *APNSStore) Get(token string) (APNSDevice, bool) {
	tok, ok := sanitizeAPNSToken(token)
	if !ok {
		return APNSDevice{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, exists := s.devices[tok]
	return d, exists
}

// List returns all registered APNs devices.
func (s *APNSStore) List() []APNSDevice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]APNSDevice, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, d)
	}
	return out
}

// Count returns the number of registered APNs devices.
func (s *APNSStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.devices)
}

// APNSSender delivers native iOS notifications directly to Apple APNs over HTTP/2.
type APNSSender struct {
	cfg                APNSConfig
	key                *ecdsa.PrivateKey
	store              *APNSStore
	client             *http.Client
	jwtMu              sync.Mutex
	jwtTok             string
	jwtAt              time.Time
	sendFn             func(ctx context.Context, dev APNSDevice, note Notification) error
	sendLiveActivityFn func(ctx context.Context, target LiveActivityTarget, req LiveActivityPushRequest) error
	baseURL            string // optional override for tests
}

// LoadAPNSFromEnvOrFile attempts to initialize an APNSSender from environment
// variables (AGY_APNS_KEY_PATH, AGY_APNS_KEY_ID, AGY_APNS_TEAM_ID,
// AGY_APNS_BUNDLE_ID, AGY_APNS_SANDBOX) or configPath (~/.agy-remote/apns.json).
// Returns (nil, nil) if APNs is not configured.
func LoadAPNSFromEnvOrFile(configPath, devicesPath string) (*APNSSender, error) {
	var cfg APNSConfig
	if raw, err := os.ReadFile(configPath); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if v := strings.TrimSpace(os.Getenv("AGY_APNS_KEY_PATH")); v != "" {
		cfg.KeyPath = v
	}
	if v := strings.TrimSpace(os.Getenv("AGY_APNS_KEY_ID")); v != "" {
		cfg.KeyID = v
	}
	if v := strings.TrimSpace(os.Getenv("AGY_APNS_TEAM_ID")); v != "" {
		cfg.TeamID = v
	}
	if v := strings.TrimSpace(os.Getenv("AGY_APNS_BUNDLE_ID")); v != "" {
		cfg.BundleID = v
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_APNS_SANDBOX"))); v == "1" || v == "true" || v == "yes" {
		cfg.Sandbox = true
	}

	store, err := NewAPNSStore(devicesPath)
	if err != nil {
		return nil, err
	}
	if cfg.KeyPath == "" || cfg.KeyID == "" || cfg.TeamID == "" || cfg.BundleID == "" {
		// Return a store-only sender (Configured() == false) so device registration
		// still works before the user drops apns.json in place.
		return &APNSSender{cfg: cfg, store: store}, nil
	}
	return NewAPNSSender(cfg, store)
}

// NewAPNSSender parses the PKCS#8 .p8 private key and builds an HTTP/2 APNs sender.
func NewAPNSSender(cfg APNSConfig, store *APNSStore) (*APNSSender, error) {
	keyPath := expandHomePath(cfg.KeyPath)
	pemBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read APNs .p8 key: %w", err)
	}
	key, err := parseAPNSPrivateKey(pemBytes)
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{
		ForceAttemptHTTP2: true,
	}
	s := &APNSSender{
		cfg:    cfg,
		key:    key,
		store:  store,
		client: &http.Client{Transport: tr, Timeout: 15 * time.Second},
	}
	return s, nil
}

func expandHomePath(p string) string {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func parseAPNSPrivateKey(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("invalid PEM in APNs .p8 file")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		// Also accept SEC1 EC keys just in case.
		if ec, err2 := x509.ParseECPrivateKey(block.Bytes); err2 == nil {
			return ec, nil
		}
		return nil, fmt.Errorf("parse APNs .p8 key: %w", err)
	}
	ec, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("APNs .p8 key is not ECDSA")
	}
	return ec, nil
}

// Configured reports whether valid APNs signing credentials are loaded.
func (a *APNSSender) Configured() bool {
	return a != nil && a.key != nil && a.cfg.KeyID != "" && a.cfg.TeamID != "" && a.cfg.BundleID != ""
}

// Store returns the underlying APNs device token store.
func (a *APNSSender) Store() *APNSStore {
	if a == nil {
		return nil
	}
	return a.store
}

func (a *APNSSender) providerJWT() (string, error) {
	a.jwtMu.Lock()
	defer a.jwtMu.Unlock()
	if a.jwtTok != "" && time.Since(a.jwtAt) < apnsTokenTTL {
		return a.jwtTok, nil
	}
	hdrJSON, _ := json.Marshal(map[string]string{
		"alg": "ES256",
		"kid": a.cfg.KeyID,
	})
	now := time.Now()
	claimsJSON, _ := json.Marshal(map[string]any{
		"iss": a.cfg.TeamID,
		"iat": now.Unix(),
	})
	signingInput := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, a.key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	rBytes := r.Bytes()
	sBytes := s.Bytes()
	copy(sig[32-len(rBytes):32], rBytes)
	copy(sig[64-len(sBytes):64], sBytes)

	tok := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	a.jwtTok = tok
	a.jwtAt = now
	return tok, nil
}

func (a *APNSSender) sendOne(ctx context.Context, dev APNSDevice, note Notification) error {
	if a.sendFn != nil {
		return a.sendFn(ctx, dev, note)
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
		if dev.Sandbox || a.cfg.Sandbox {
			host = apnsSandboxHost
		} else {
			host = apnsProdHost
		}
	}

	title := strings.TrimSpace(note.Title)
	if title == "" {
		title = "Antigravity"
	}
	body := strings.TrimSpace(note.Body)
	if body == "" {
		body = "有新动态"
	}
	urlPath := note.URL
	if urlPath == "" || !strings.HasPrefix(urlPath, "/") {
		urlPath = "/"
	}

	threadID := strings.TrimSpace(note.CascadeID)
	if threadID == "" {
		threadID = strings.TrimSpace(note.Tag)
	}
	if threadID == "" {
		threadID = "antigravity"
	}
	apsDict := map[string]any{
		"alert": map[string]string{
			"title": title,
			"body":  body,
		},
		"sound":     "default",
		"badge":     1,
		"thread-id": threadID,
	}
	if lvl := strings.TrimSpace(note.InterruptionLevel); lvl == "time-sensitive" || lvl == "active" || lvl == "passive" {
		apsDict["interruption-level"] = lvl
	}

	payload := map[string]any{
		"aps": apsDict,
		"url": urlPath,
		"tag": note.Tag,
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(host, "/")+"/3/device/"+dev.Token, bytes.NewReader(rawBody))
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "bearer "+jwt)
	req.Header.Set("apns-topic", a.cfg.BundleID)
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("apns-priority", "10")
	req.Header.Set("content-type", "application/json")
	if cid := strings.TrimSpace(note.CascadeID); cid != "" {
		collapseID := "cascade-" + cid
		if len(collapseID) > 64 {
			collapseID = collapseID[:64]
		}
		req.Header.Set("apns-collapse-id", collapseID)
	}

	resp, err := a.client.Do(req)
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
	return fmt.Errorf("APNs HTTP %d: %s", resp.StatusCode, respStr)
}

// Broadcast delivers note to all registered native iOS APNs devices.
func (a *APNSSender) Broadcast(ctx context.Context, note Notification) (sent int, lastErr error) {
	if a == nil || a.store == nil || !a.Configured() {
		return 0, nil
	}
	devices := a.store.List()
	if len(devices) == 0 {
		return 0, nil
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, dev := range devices {
		wg.Add(1)
		go func(dev APNSDevice) {
			defer wg.Done()
			err := a.sendOne(ctx, dev, note)
			if err == nil {
				mu.Lock()
				sent++
				mu.Unlock()
				return
			}
			if errors.Is(err, ErrSubscriptionGone) {
				_ = a.store.Remove(dev.Token)
				return
			}
			mu.Lock()
			lastErr = err
			mu.Unlock()
			log.Printf("[apns] send to %s failed: %v", dev.Label, err)
		}(dev)
	}
	wg.Wait()
	return sent, lastErr
}

// SendToToken delivers note to a single registered APNs device token.
func (a *APNSSender) SendToToken(ctx context.Context, token string, note Notification) error {
	if a == nil || !a.Configured() {
		return errors.New("服务端尚未配置 APNs .p8 推送密钥")
	}
	dev, ok := a.store.Get(token)
	if !ok {
		return errors.New("当前 iOS 设备尚未完成推送注册")
	}
	err := a.sendOne(ctx, dev, note)
	if errors.Is(err, ErrSubscriptionGone) {
		_ = a.store.Remove(dev.Token)
		return errors.New("当前设备推送令牌已失效，请重新打开 App")
	}
	return err
}
