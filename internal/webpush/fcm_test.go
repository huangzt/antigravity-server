package webpush

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	fcmTestTokGood  = "fGoodToken_123:APA91bHgood-token-value"
	fcmTestTokGood2 = "fGoodToken_456:APA91bHsecond-token"
	fcmTestTokDead  = "fDeadToken_404:APA91bHdead-token-value"
	fcmTestTokUnreg = "fUnregToken_400:APA91bHunregistered"
	fcmTestTokSIDM  = "fMismatch_403:APA91bHsender-mismatch"
)

var (
	fcmTestKeyOnce sync.Once
	fcmTestKey     *rsa.PrivateKey
)

func testRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	fcmTestKeyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		fcmTestKey = k
	})
	return fcmTestKey
}

func testServiceAccountJSON(t *testing.T, tokenURI string) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(testRSAKey(t))
	if err != nil {
		t.Fatal(err)
	}
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	raw, _ := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     "sa-project",
		"private_key_id": "kid-1",
		"private_key":    pemStr,
		"client_email":   "push@sa-project.iam.gserviceaccount.com",
		"token_uri":      tokenURI,
	})
	return raw
}

func clearFCMEnv(t *testing.T) {
	for _, k := range []string{"AGY_FCM_SERVICE_ACCOUNT_PATH", "AGY_FCM_CREDENTIALS", "AGY_FCM_PROJECT_ID", "AGY_FCM_DISABLED"} {
		t.Setenv(k, "")
	}
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

func TestLoadFCMConfigVariants(t *testing.T) {
	clearFCMEnv(t)
	dir := t.TempDir()
	saPath := filepath.Join(dir, "sa.json")
	if err := os.WriteFile(saPath, testServiceAccountJSON(t, ""), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Not configured: silently disabled, but registration store works.
	f, err := LoadFCMFromEnvOrFile(filepath.Join(dir, "missing-fcm.json"), filepath.Join(dir, "fcm-devices.json"))
	if err != nil || f == nil || f.Configured() || f.Store() == nil {
		t.Fatalf("unconfigured: f=%v err=%v", f, err)
	}
	if n, err := f.Broadcast(context.Background(), Notification{Title: "x"}); n != 0 || err != nil {
		t.Fatalf("unconfigured broadcast should be a no-op, got %d %v", n, err)
	}

	// 2. fcm.json pointing at the service account, with projectId override.
	cfgPath := filepath.Join(dir, "fcm.json")
	_ = os.WriteFile(cfgPath, []byte(`{"serviceAccountPath":"`+saPath+`","projectId":"override-proj"}`), 0o600)
	f, err = LoadFCMFromEnvOrFile(cfgPath, filepath.Join(dir, "fcm-devices.json"))
	if err != nil || !f.Configured() || f.projectID != "override-proj" || f.tokenURL != fcmDefaultTokenURL {
		t.Fatalf("pointer config: err=%v configured=%v project=%q tokenURL=%q", err, f.Configured(), f.projectID, f.tokenURL)
	}

	// 3. fcm.json is the service account itself.
	inlinePath := filepath.Join(dir, "fcm-inline.json")
	_ = os.WriteFile(inlinePath, testServiceAccountJSON(t, "https://example.test/token"), 0o600)
	f, err = LoadFCMFromEnvOrFile(inlinePath, filepath.Join(dir, "fcm-devices.json"))
	if err != nil || !f.Configured() || f.projectID != "sa-project" || f.tokenURL != "https://example.test/token" {
		t.Fatalf("inline config: err=%v project=%q tokenURL=%q", err, f.projectID, f.tokenURL)
	}

	// 4. Env overrides win.
	t.Setenv("AGY_FCM_SERVICE_ACCOUNT_PATH", saPath)
	t.Setenv("AGY_FCM_PROJECT_ID", "env-proj")
	f, err = LoadFCMFromEnvOrFile(filepath.Join(dir, "missing-fcm.json"), filepath.Join(dir, "fcm-devices.json"))
	if err != nil || !f.Configured() || f.projectID != "env-proj" {
		t.Fatalf("env config: err=%v project=%q", err, f.projectID)
	}

	// 5. Disabled switch.
	t.Setenv("AGY_FCM_DISABLED", "1")
	f, err = LoadFCMFromEnvOrFile(cfgPath, filepath.Join(dir, "fcm-devices.json"))
	if err != nil || f.Configured() {
		t.Fatalf("disabled: err=%v configured=%v", err, f.Configured())
	}
	t.Setenv("AGY_FCM_DISABLED", "")

	// 6. Broken service account path: error reported, store-only sender kept.
	t.Setenv("AGY_FCM_SERVICE_ACCOUNT_PATH", filepath.Join(dir, "nope.json"))
	f, err = LoadFCMFromEnvOrFile(cfgPath, filepath.Join(dir, "fcm-devices.json"))
	if err == nil || f == nil || f.Configured() || f.Store() == nil {
		t.Fatalf("broken path: f=%v err=%v", f, err)
	}
}

func TestFCMStorePersistenceAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fcm-devices.json")
	st, err := NewFCMStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Upsert(FCMDevice{Token: "short"}); err == nil {
		t.Fatal("short token should be rejected")
	}
	if err := st.Upsert(FCMDevice{Token: "bad token with spaces and more chars"}); err == nil {
		t.Fatal("token with spaces should be rejected")
	}
	if err := st.Upsert(FCMDevice{Token: "  " + fcmTestTokGood + "  ", Label: "Pixel"}); err != nil {
		t.Fatal(err)
	}
	st2, err := NewFCMStore(path)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := st2.Get(fcmTestTokGood)
	if !ok || d.Platform != "android" || d.Label != "Pixel" || d.UpdatedAt == 0 {
		t.Fatalf("reloaded device = %+v ok=%v", d, ok)
	}
}

// fcmFake is an httptest stand-in for both the Google OAuth2 token endpoint
// and the FCM HTTP v1 send endpoint.
type fcmFake struct {
	t          *testing.T
	srv        *httptest.Server
	key        *rsa.PublicKey
	mu         sync.Mutex
	tokenCalls int
	sendCalls  int
	fail401    int // number of upcoming send calls to reject with 401
	messages   map[string]fcmMessage
	lastAuth   string
}

func newFCMFake(t *testing.T) *fcmFake {
	ff := &fcmFake{t: t, key: &testRSAKey(t).PublicKey, messages: map[string]fcmMessage{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", ff.handleToken)
	mux.HandleFunc("/v1/projects/test-proj/messages:send", ff.handleSend)
	ff.srv = httptest.NewServer(mux)
	t.Cleanup(ff.srv.Close)
	return ff
}

func (ff *fcmFake) handleToken(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(body))
	if form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
		http.Error(w, "bad grant", http.StatusBadRequest)
		return
	}
	parts := strings.Split(form.Get("assertion"), ".")
	if len(parts) != 3 {
		http.Error(w, "bad jwt", http.StatusBadRequest)
		return
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(ff.key, crypto.SHA256, digest[:], sig); err != nil {
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	claimsRaw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	_ = json.Unmarshal(claimsRaw, &claims)
	if claims["iss"] != "push@sa-project.iam.gserviceaccount.com" || claims["scope"] != fcmScope || claims["aud"] != ff.srv.URL+"/token" {
		http.Error(w, "bad claims", http.StatusBadRequest)
		return
	}
	ff.mu.Lock()
	ff.tokenCalls++
	n := ff.tokenCalls
	ff.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ya29.test-" + string(rune('0'+n)), "expires_in": 3600, "token_type": "Bearer"})
}

func (ff *fcmFake) handleSend(w http.ResponseWriter, r *http.Request) {
	ff.mu.Lock()
	ff.sendCalls++
	ff.lastAuth = r.Header.Get("Authorization")
	if ff.fail401 > 0 {
		ff.fail401--
		ff.mu.Unlock()
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"code":401,"status":"UNAUTHENTICATED"}}`)
		return
	}
	ff.mu.Unlock()
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "+"ya29"+".test-") {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var env struct {
		Message fcmMessage `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	switch env.Message.Token {
	case fcmTestTokDead:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`)
		return
	case fcmTestTokUnreg:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"code":400,"message":"The registration token is not a valid FCM registration token","status":"INVALID_ARGUMENT"}}`)
		return
	case fcmTestTokSIDM:
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"code":403,"status":"PERMISSION_DENIED","details":[{"errorCode":"SENDER_ID_MISMATCH"}]}}`)
		return
	}
	ff.mu.Lock()
	ff.messages[env.Message.Token] = env.Message
	ff.mu.Unlock()
	_, _ = io.WriteString(w, `{"name":"projects/test-proj/messages/1"}`)
}

func (ff *fcmFake) message(tok string) (fcmMessage, bool) {
	ff.mu.Lock()
	defer ff.mu.Unlock()
	m, ok := ff.messages[tok]
	return m, ok
}

func (ff *fcmFake) reset() {
	ff.mu.Lock()
	ff.messages = map[string]fcmMessage{}
	ff.mu.Unlock()
}

func newTestFCMSender(t *testing.T, ff *fcmFake, clk *fakeClock) *FCMSender {
	t.Helper()
	var sa fcmServiceAccount
	if err := json.Unmarshal(testServiceAccountJSON(t, ff.srv.URL+"/token"), &sa); err != nil {
		t.Fatal(err)
	}
	store, err := NewFCMStore(filepath.Join(t.TempDir(), "fcm-devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFCMSender(FCMConfig{ProjectID: "test-proj"}, &sa, store)
	if err != nil {
		t.Fatal(err)
	}
	f.sendBase = ff.srv.URL
	f.client = ff.srv.Client()
	if clk != nil {
		f.now = clk.Now
	}
	return f
}

func TestFCMAccessTokenCaching(t *testing.T) {
	ff := newFCMFake(t)
	clk := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	f := newTestFCMSender(t, ff, clk)
	ctx := context.Background()

	tok1, err := f.accessToken(ctx)
	if err != nil || tok1 == "" {
		t.Fatalf("first token: %q %v", tok1, err)
	}
	clk.Advance(30 * time.Minute)
	tok2, _ := f.accessToken(ctx)
	if tok2 != tok1 || ff.tokenCalls != 1 {
		t.Fatalf("expected cached token, got %q (calls=%d)", tok2, ff.tokenCalls)
	}
	// Within the refresh skew of expiry -> refresh.
	clk.Advance(29 * time.Minute)
	tok3, _ := f.accessToken(ctx)
	if tok3 == tok1 || ff.tokenCalls != 2 {
		t.Fatalf("expected refreshed token, got %q (calls=%d)", tok3, ff.tokenCalls)
	}

	// A 401 from FCM invalidates the cached token and retries once.
	_ = f.store.Upsert(FCMDevice{Token: fcmTestTokGood})
	ff.fail401 = 1
	if err := f.SendToToken(ctx, fcmTestTokGood, Notification{Title: "t"}); err != nil {
		t.Fatalf("send after 401 retry: %v", err)
	}
	if ff.tokenCalls != 3 || ff.sendCalls != 2 {
		t.Fatalf("401 retry: tokenCalls=%d sendCalls=%d", ff.tokenCalls, ff.sendCalls)
	}
}

func TestFCMAlertPayloadAndInvalidTokenPruning(t *testing.T) {
	ff := newFCMFake(t)
	f := newTestFCMSender(t, ff, nil)
	for _, tok := range []string{fcmTestTokGood, fcmTestTokDead, fcmTestTokUnreg, fcmTestTokSIDM} {
		if err := f.store.Upsert(FCMDevice{Token: tok, Label: tok[:6]}); err != nil {
			t.Fatal(err)
		}
	}
	// Broadcast through the combined Sender, which must include FCM.
	sender := NewSender(nil, nil).WithFCM(f)
	sent, err := sender.Broadcast(context.Background(), Notification{
		Title:             "⚠️ 需要确认终端命令",
		Body:              "rm -rf build",
		URL:               "/c/abc-123",
		CascadeID:         "abc-123",
		Tag:               "7abc-123",
		InterruptionLevel: "time-sensitive",
		Status:            "WAITING_APPROVAL",
	})
	if sent != 1 || err != nil {
		t.Fatalf("broadcast sent=%d err=%v", sent, err)
	}
	if n := f.store.Count(); n != 1 {
		t.Fatalf("dead tokens should be pruned, %d left", n)
	}
	if _, ok := f.store.Get(fcmTestTokGood); !ok {
		t.Fatal("good token must stay registered")
	}
	msg, ok := ff.message(fcmTestTokGood)
	if !ok {
		t.Fatal("good token did not receive the message")
	}
	want := map[string]string{
		"type":              "alert",
		"title":             "⚠️ 需要确认终端命令",
		"body":              "rm -rf build",
		"url":               "/c/abc-123",
		"conversationId":    "abc-123",
		"tag":               "7abc-123",
		"interruptionLevel": "time-sensitive",
		"status":            "WAITING_APPROVAL",
	}
	for k, v := range want {
		if msg.Data[k] != v {
			t.Errorf("data[%q] = %q, want %q", k, msg.Data[k], v)
		}
	}
	if msg.Data["sentAt"] == "" {
		t.Error("sentAt missing")
	}
	if msg.Android == nil || msg.Android.Priority != "HIGH" || msg.Android.CollapseKey != "cascade-abc-123" || msg.Android.TTL != "86400s" {
		t.Errorf("android config = %+v", msg.Android)
	}

	// URL-only notifications still carry the conversation id; empty -> "/".
	m := f.buildFCMAlertMessage(fcmTestTokGood, Notification{URL: "/c/xyz?x=1"})
	if m.Data["conversationId"] != "xyz" || m.Data["title"] != "Antigravity" || m.Data["body"] == "" {
		t.Errorf("url-only data = %+v", m.Data)
	}
	m = f.buildFCMAlertMessage(fcmTestTokGood, Notification{Title: "x"})
	if m.Data["url"] != "/" || m.Data["conversationId"] != "" || m.Android.CollapseKey != "" {
		t.Errorf("no-conversation data = %+v android=%+v", m.Data, m.Android)
	}

	// SendToToken on a dead token removes it and reports a friendly error.
	_ = f.store.Upsert(FCMDevice{Token: fcmTestTokDead})
	if err := f.SendToToken(context.Background(), fcmTestTokDead, Notification{Title: "x"}); err == nil {
		t.Fatal("expected error for dead token")
	}
	if _, ok := f.store.Get(fcmTestTokDead); ok {
		t.Fatal("dead token should be removed after SendToToken")
	}
}

func TestFCMStatusPayloadAndThrottle(t *testing.T) {
	ff := newFCMFake(t)
	clk := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	f := newTestFCMSender(t, ff, clk)
	_ = f.store.Upsert(FCMDevice{Token: fcmTestTokGood})
	ctx := context.Background()
	push := func(u FCMStatusUpdate) (fcmMessage, bool) {
		ff.reset()
		n, err := f.PushStatus(ctx, u)
		if err != nil {
			t.Fatalf("PushStatus: %v", err)
		}
		m, ok := ff.message(fcmTestTokGood)
		if (n == 1) != ok {
			t.Fatalf("sent=%d but delivered=%v", n, ok)
		}
		return m, ok
	}

	m, ok := push(FCMStatusUpdate{CascadeID: "c1", ConversationTitle: "修复登录", Status: "RUNNING", StepCount: 3, LatestAction: "运行测试"})
	if !ok {
		t.Fatal("first RUNNING update should be sent")
	}
	want := map[string]string{
		"type": "status", "conversationId": "c1", "url": "/c/c1", "conversationTitle": "修复登录",
		"status": "RUNNING", "stepCount": "3", "latestAction": "运行测试", "hasPendingAction": "false",
	}
	for k, v := range want {
		if m.Data[k] != v {
			t.Errorf("status data[%q] = %q, want %q", k, m.Data[k], v)
		}
	}
	if m.Android.Priority != "NORMAL" || m.Android.CollapseKey != "status-c1" || m.Android.TTL != "600s" {
		t.Errorf("RUNNING android config = %+v", m.Android)
	}

	clk.Advance(5 * time.Second)
	if _, ok := push(FCMStatusUpdate{CascadeID: "c1", Status: "RUNNING", StepCount: 4, LatestAction: "编译"}); ok {
		t.Fatal("same-status update within 15s should be throttled")
	}
	clk.Advance(11 * time.Second)
	if _, ok := push(FCMStatusUpdate{CascadeID: "c1", Status: "RUNNING", StepCount: 5, LatestAction: "编译"}); !ok {
		t.Fatal("same-status update after 15s should be sent")
	}
	clk.Advance(time.Second)
	m, ok = push(FCMStatusUpdate{CascadeID: "c1", Status: "WAITING_APPROVAL", StepCount: 5, LatestAction: "待确认命令: rm -rf", HasPendingAction: true})
	if !ok || m.Android.Priority != "HIGH" || m.Data["hasPendingAction"] != "true" {
		t.Fatalf("status change must be immediate + HIGH, ok=%v msg=%+v", ok, m)
	}
	if _, ok := push(FCMStatusUpdate{CascadeID: "c2", Status: "RUNNING"}); !ok {
		t.Fatal("throttling must be per conversation")
	}
	if m, ok = push(FCMStatusUpdate{CascadeID: "c1", Status: "COMPLETED", StepCount: 9}); !ok || m.Android.Priority != "HIGH" {
		t.Fatal("terminal status should be sent with HIGH priority")
	}
	clk.Advance(time.Minute)
	if _, ok := push(FCMStatusUpdate{CascadeID: "c1", Status: "COMPLETED", StepCount: 9, LatestAction: "done"}); ok {
		t.Fatal("duplicate terminal status should be skipped")
	}
	if _, ok := push(FCMStatusUpdate{CascadeID: "", Status: "RUNNING"}); ok {
		t.Fatal("empty conversation id must be ignored")
	}
}

func TestFCMHandlersRegisterTestUnregister(t *testing.T) {
	ff := newFCMFake(t)
	f := newTestFCMSender(t, ff, nil)
	h := NewHandler(nil, nil, NewSender(nil, nil).WithFCM(f))
	mux := http.NewServeMux()
	h.Register(mux)

	post := func(path, body string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	if code, out := post(FCMRegisterPath, `{"token":"`+fcmTestTokGood+`","label":"Pixel 8","platform":"android"}`); code != 200 || out["deviceCount"] != float64(1) || out["fcmConfigured"] != true {
		t.Fatalf("fcm register: %d %v", code, out)
	}
	// The existing iOS route delegates to FCM when platform=android.
	if code, out := post(APNSRegisterPath, `{"token":"`+fcmTestTokGood2+`","platform":"android"}`); code != 200 || out["deviceCount"] != float64(2) {
		t.Fatalf("apns register (android): %d %v", code, out)
	}
	if d, _ := f.store.Get(fcmTestTokGood2); d.Label != "Android App" || d.Platform != "android" {
		t.Fatalf("default label/platform: %+v", d)
	}
	if code, _ := post(FCMRegisterPath, `{"token":"bad"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid token should be 400, got %d", code)
	}

	if code, out := post(APNSTestPath, `{"platform":"android","token":"`+fcmTestTokGood+`","url":"/c/xyz"}`); code != 200 || out["sent"] != float64(1) {
		t.Fatalf("apns test (android): %d %v", code, out)
	}
	if m, ok := ff.message(fcmTestTokGood); !ok || m.Data["conversationId"] != "xyz" || m.Data["tag"] != "agy-fcm-test" {
		t.Fatalf("test push payload: %+v ok=%v", m.Data, ok)
	}
	if code, out := post(FCMTestPath, `{}`); code != 200 || out["sent"] != float64(2) {
		t.Fatalf("fcm broadcast test: %d %v", code, out)
	}
	// Generic Web Push test route also reaches Android devices.
	if code, out := post(TestAPIPath, `{}`); code != 200 || out["sent"] != float64(2) {
		t.Fatalf("generic test route: %d %v", code, out)
	}

	if code, out := post(FCMUnregisterPath, `{"token":"`+fcmTestTokGood+`"}`); code != 200 || out["deviceCount"] != float64(1) {
		t.Fatalf("fcm unregister: %d %v", code, out)
	}
	if code, out := post(APNSUnregisterPath, `{"platform":"android","token":"`+fcmTestTokGood2+`"}`); code != 200 || out["deviceCount"] != float64(0) {
		t.Fatalf("apns unregister (android): %d %v", code, out)
	}

	// Unconfigured FCM: test endpoint reports a config error, APNs untouched.
	storeOnly := &FCMSender{store: f.store}
	h2 := NewHandler(nil, nil, NewSender(nil, nil).WithFCM(storeOnly))
	mux2 := http.NewServeMux()
	h2.Register(mux2)
	rec := httptest.NewRecorder()
	mux2.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, FCMTestPath, strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "fcm.json") {
		t.Fatalf("unconfigured fcm test: %d %s", rec.Code, rec.Body.String())
	}
}
