package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AFSlayer/antigravity-server/internal/lsproc"
)

// TestEncryptPayloadRFC8291Vector verifies our aes128gcm implementation
// byte-for-byte against the official RFC 8291 Appendix A test vector.
func TestEncryptPayloadRFC8291Vector(t *testing.T) {
	uaPub, err := base64.RawURLEncoding.DecodeString("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	if err != nil {
		t.Fatal(err)
	}
	authSecret, err := base64.RawURLEncoding.DecodeString("BTBZMqHH6r4Tts7J_aSIgg")
	if err != nil {
		t.Fatal(err)
	}
	asPrivBytes, err := base64.RawURLEncoding.DecodeString("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	if err != nil {
		t.Fatal(err)
	}
	asPriv, err := ecdh.P256().NewPrivateKey(asPrivBytes)
	if err != nil {
		t.Fatal(err)
	}
	salt, err := base64.RawURLEncoding.DecodeString("DGv6ra1nlYgDCS1FRnbzlw")
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("When I grow up, I want to be a watermelon")

	got, err := encryptPayloadWith(plaintext, uaPub, authSecret, asPriv, salt)
	if err != nil {
		t.Fatalf("encryptPayloadWith failed: %v", err)
	}

	want, err := base64.RawURLEncoding.DecodeString(
		"DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("RFC 8291 mismatch:\ngot : %s\nwant: %s",
			base64.RawURLEncoding.EncodeToString(got),
			base64.RawURLEncoding.EncodeToString(want))
	}
}

func TestEncryptDecryptRoundTripAndVAPIDVerify(t *testing.T) {
	// Generate UA subscription keypair and auth secret.
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)

	plaintext := []byte(`{"title":"回复完成","body":"点击查看"}`)
	ciphertextBody, err := encryptPayload(plaintext, uaPriv.PublicKey().Bytes(), authSecret)
	if err != nil {
		t.Fatalf("encryptPayload: %v", err)
	}

	// Receiver (UA) side decryption per RFC 8291.
	salt := ciphertextBody[:16]
	rs := binary.BigEndian.Uint32(ciphertextBody[16:20])
	if rs != recordSize {
		t.Fatalf("rs = %d, want %d", rs, recordSize)
	}
	idLen := int(ciphertextBody[20])
	asPubBytes := ciphertextBody[21 : 21+idLen]
	encRecord := ciphertextBody[21+idLen:]

	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := uaPriv.ECDH(asPub)
	if err != nil {
		t.Fatal(err)
	}
	prkKey := hkdfExtract(authSecret, shared)
	var keyInfo []byte
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPriv.PublicKey().Bytes()...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm := hkdfExpandSingleBlock(prkKey, keyInfo, 32)
	prk := hkdfExtract(salt, ikm)
	cek := hkdfExpandSingleBlock(prk, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdfExpandSingleBlock(prk, []byte("Content-Encoding: nonce\x00"), 12)

	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	dec, err := gcm.Open(nil, nonce, encRecord, nil)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if len(dec) == 0 || dec[len(dec)-1] != 0x02 {
		t.Fatalf("missing RFC 8188 final delimiter 0x02: %x", dec)
	}
	if !bytes.Equal(dec[:len(dec)-1], plaintext) {
		t.Fatalf("decrypted %q != %q", dec[:len(dec)-1], plaintext)
	}

	// Verify VAPID JWT signature with public key.
	vapid, err := LoadOrCreateVAPID(filepath.Join(t.TempDir(), "vapid.json"))
	if err != nil {
		t.Fatal(err)
	}
	header, err := vapid.SignVAPID("https://web.push.apple.com/QSomeEndpoint", defaultVAPIDSubject, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(header, "vapid t=") || !strings.Contains(header, ", k="+vapid.PublicKey) {
		t.Fatalf("unexpected VAPID header: %s", header)
	}
	jwtStr := strings.TrimPrefix(strings.Split(header, ",")[0], "vapid t=")
	parts := strings.Split(jwtStr, ".")
	if len(parts) != 3 {
		t.Fatalf("malformed JWT: %s", jwtStr)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sigBytes) != 64 {
		t.Fatalf("invalid ES256 sig len=%d err=%v", len(sigBytes), err)
	}
	pubBytes, _ := decodeB64(vapid.PublicKey)
	pub := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(pubBytes[1:33]),
		Y:     new(big.Int).SetBytes(pubBytes[33:65]),
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	rVal := new(big.Int).SetBytes(sigBytes[:32])
	sVal := new(big.Int).SetBytes(sigBytes[32:])
	if !ecdsa.Verify(pub, digest[:], rVal, sVal) {
		t.Fatal("VAPID ES256 signature verification failed")
	}
}

func TestStoreValidationAndHandlerFlow(t *testing.T) {
	dir := t.TempDir()
	vapid, err := LoadOrCreateVAPID(filepath.Join(dir, "vapid.json"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(filepath.Join(dir, "subs.json"))
	if err != nil {
		t.Fatal(err)
	}
	sender := NewSender(vapid, store)

	var delivered []Notification
	var mu sync.Mutex
	sender.sendFn = func(ctx context.Context, client *http.Client, v *VAPIDKeys, sub Subscription, note Notification) error {
		mu.Lock()
		delivered = append(delivered, note)
		mu.Unlock()
		return nil
	}

	mux := http.NewServeMux()
	NewHandler(vapid, store, sender).Register(mux)

	// /sw.js must be served with JS content-type and Service-Worker-Allowed: /
	recSW := httptest.NewRecorder()
	mux.ServeHTTP(recSW, httptest.NewRequest(http.MethodGet, ServiceWorkerPath, nil))
	if recSW.Code != http.StatusOK || recSW.Header().Get("Service-Worker-Allowed") != "/" {
		t.Fatalf("sw.js unexpected response: code=%d hdr=%v", recSW.Code, recSW.Header())
	}

	// Reject loopback SSRF endpoint
	badReq := httptest.NewRequest(http.MethodPost, SubscribeAPIPath, strings.NewReader(`{"endpoint":"https://127.0.0.1/push","keys":{"p256dh":"a","auth":"b"}}`))
	badReq.Host = "example.com"
	badReq.Header.Set("Origin", "https://example.com")
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, badReq)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for loopback endpoint, got %d", recBad.Code)
	}

	// Valid Apple Push subscription
	uaPriv, _ := ecdh.P256().GenerateKey(rand.Reader)
	authSec := make([]byte, 16)
	_, _ = rand.Read(authSec)
	subPayload, _ := json.Marshal(map[string]any{
		"endpoint": "https://web.push.apple.com/QValidDevice123",
		"keys": map[string]string{
			"p256dh": base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
			"auth":   base64.RawURLEncoding.EncodeToString(authSec),
		},
	})
	subReq := httptest.NewRequest(http.MethodPost, SubscribeAPIPath, bytes.NewReader(subPayload))
	subReq.Host = "mac.ngrok.ydlims.net:8444"
	subReq.Header.Set("Origin", "https://mac.ngrok.ydlims.net:8444")
	subReq.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)")
	recSub := httptest.NewRecorder()
	mux.ServeHTTP(recSub, subReq)
	if recSub.Code != http.StatusOK || store.Count() != 1 {
		t.Fatalf("subscribe failed: code=%d body=%s count=%d", recSub.Code, recSub.Body.String(), store.Count())
	}

	// Trigger test notification
	testReq := httptest.NewRequest(http.MethodPost, TestAPIPath, strings.NewReader(`{"endpoint":"https://web.push.apple.com/QValidDevice123"}`))
	testReq.Host = "mac.ngrok.ydlims.net:8444"
	testReq.Header.Set("Origin", "https://mac.ngrok.ydlims.net:8444")
	recTest := httptest.NewRecorder()
	mux.ServeHTTP(recTest, testReq)
	if recTest.Code != http.StatusOK {
		t.Fatalf("test push failed: code=%d body=%s", recTest.Code, recTest.Body.String())
	}
	if len(delivered) != 1 || !strings.Contains(delivered[0].Title, "测试成功") {
		t.Fatalf("unexpected delivered notifications: %+v", delivered)
	}

	// Unsubscribe
	unsubReq := httptest.NewRequest(http.MethodPost, UnsubscribePath, strings.NewReader(`{"endpoint":"https://web.push.apple.com/QValidDevice123"}`))
	unsubReq.Host = "mac.ngrok.ydlims.net:8444"
	unsubReq.Header.Set("Origin", "https://mac.ngrok.ydlims.net:8444")
	recUnsub := httptest.NewRecorder()
	mux.ServeHTTP(recUnsub, unsubReq)
	if recUnsub.Code != http.StatusOK || store.Count() != 0 {
		t.Fatalf("unsubscribe failed: code=%d count=%d", recUnsub.Code, store.Count())
	}
}

func writeConnectFrame(w http.ResponseWriter, flusher http.Flusher, flags byte, payload any) {
	data, _ := json.Marshal(payload)
	var hdr [5]byte
	hdr[0] = flags
	binary.BigEndian.PutUint32(hdr[1:5], uint32(len(data)))
	_, _ = w.Write(hdr[:])
	_, _ = w.Write(data)
	flusher.Flush()
}

func TestWatcherStreamFiltersSubagentsAndCLISources(t *testing.T) {
	frameCh := make(chan summaryStreamFrame, 10)
	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		for f := range frameCh {
			writeConnectFrame(w, flusher, 0x00, f)
		}
		writeConnectFrame(w, flusher, 0x02, map[string]any{})
	}))
	t.Cleanup(func() {
		close(frameCh)
		lsSrv.Close()
	})

	dir := t.TempDir()
	vapid, _ := LoadOrCreateVAPID(filepath.Join(dir, "vapid.json"))
	store, _ := NewStore(filepath.Join(dir, "subs.json"))
	uaPriv, _ := ecdh.P256().GenerateKey(rand.Reader)
	authSec := make([]byte, 16)
	_, _ = rand.Read(authSec)
	_ = store.Add(Subscription{
		Endpoint: "https://web.push.apple.com/QWatcherTest",
		Keys: SubscriptionKeys{
			P256DH: base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
			Auth:   base64.RawURLEncoding.EncodeToString(authSec),
		},
	})

	sender := NewSender(vapid, store)
	noteCh := make(chan Notification, 10)
	sender.sendFn = func(ctx context.Context, client *http.Client, v *VAPIDKeys, sub Subscription, note Notification) error {
		noteCh <- note
		return nil
	}

	port := lsSrv.Listener.Addr().(*net.TCPAddr).Port
	w := NewWatcher(&lsproc.Instance{Port: port, CSRFToken: "tok"}, sender, 20*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = w.consumeSummaryStream(ctx) }()

	// 1. Cold-start snapshot -> no notification
	frameCh <- summaryStreamFrame{
		Updates: map[string]trajectorySummary{
			"conv-main": {
				TrajectoryID: "traj-main",
				Status:       "CASCADE_RUN_STATUS_IDLE",
				Summary:      "修复登录态刷新",
			},
		},
	}
	select {
	case n := <-noteCh:
		t.Fatalf("unexpected notification on cold start: %+v", n)
	case <-time.After(60 * time.Millisecond):
	}

	// 2. Parent starts running, spawns subagent, parent pauses to IDLE while notFullyIdle stays true,
	//    and subagent completes + CLI task completes -> ZERO completion notifications!
	subSummaryRunning := trajectorySummary{
		TrajectoryID: "traj-sub",
		Status:       "CASCADE_RUN_STATUS_RUNNING",
		NotFullyIdle: true,
	}
	subSummaryRunning.TrajectoryMetadata.ParentConversationID = "conv-main"
	subSummaryRunning.TrajectoryMetadata.RootConversationID = "conv-main"
	subSummaryRunning.TrajectoryMetadata.NestingDepth = 1
	subSummaryRunning.TrajectoryMetadata.SubagentSpec = json.RawMessage(`{"role":"research"}`)

	subSummaryDone := subSummaryRunning
	subSummaryDone.Status = "CASCADE_RUN_STATUS_IDLE"
	subSummaryDone.NotFullyIdle = false

	cliRunning := trajectorySummary{
		TrajectoryID: "traj-cli",
		Source:       "CORTEX_TRAJECTORY_SOURCE_CLI",
		Status:       "CASCADE_RUN_STATUS_RUNNING",
		NotFullyIdle: true,
		Summary:      "CLI background task",
	}
	cliDone := cliRunning
	cliDone.Status = "CASCADE_RUN_STATUS_IDLE"
	cliDone.NotFullyIdle = false

	frameCh <- summaryStreamFrame{
		Updates: map[string]trajectorySummary{
			"conv-main": {
				TrajectoryID:      "traj-main",
				Status:            "CASCADE_RUN_STATUS_IDLE", // paused waiting on subagent!
				NotFullyIdle:      true,                      // still active overall!
				HasActiveChildren: true,
				Summary:           "修复登录态刷新",
			},
			"conv-sub": subSummaryRunning,
			"conv-cli": cliRunning,
		},
	}
	frameCh <- summaryStreamFrame{
		Updates: map[string]trajectorySummary{
			"conv-sub": subSummaryDone,
			"conv-cli": cliDone,
		},
	}
	select {
	case n := <-noteCh:
		t.Fatalf("subagent/CLI completion or paused parent should NOT notify, got %+v", n)
	case <-time.After(80 * time.Millisecond):
	}

	// 3. Waiting approval step arrives -> exact official wording + /c/conv-main URL
	cmdStep := trajectoryStep{
		Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
		Status: "CORTEX_STEP_STATUS_WAITING",
		RunCommand: &struct {
			CommandLine string `json:"commandLine"`
		}{CommandLine: "rm -rf dist"},
	}
	frameCh <- summaryStreamFrame{
		Updates: map[string]trajectorySummary{
			"conv-main": {
				TrajectoryID: "traj-main",
				Status:       "CASCADE_RUN_STATUS_RUNNING",
				NotFullyIdle: true,
				Summary:      "修复登录态刷新",
				WaitingSteps: []waitingStep{{StepIndex: 2, Step: cmdStep}},
			},
		},
	}
	select {
	case n := <-noteCh:
		if n.Title != "Requesting your permission in Terminal:" || n.Body != "Command: rm -rf dist" || n.URL != "/c/conv-main" {
			t.Fatalf("unexpected approval notification: %+v", n)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for approval notification")
	}

	// 4. Parent truly finishes (notFullyIdle -> false) -> ONE clean completion notification
	frameCh <- summaryStreamFrame{
		Updates: map[string]trajectorySummary{
			"conv-main": {
				TrajectoryID: "traj-main",
				Status:       "CASCADE_RUN_STATUS_IDLE",
				NotFullyIdle: false,
				Summary:      "修复登录态刷新",
				StepCount:    5,
			},
		},
	}
	select {
	case n := <-noteCh:
		if n.Title != "Antigravity" || n.Body != "Agent finished: 修复登录态刷新" || n.URL != "/c/conv-main" {
			t.Fatalf("unexpected completion notification: %+v", n)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for completion notification")
	}

	// 5. USER_CANCELED suppressed
	frameCh <- summaryStreamFrame{
		Updates: map[string]trajectorySummary{
			"conv-main": {
				TrajectoryID: "traj-main",
				Status:       "CASCADE_RUN_STATUS_RUNNING",
				NotFullyIdle: true,
				Summary:      "修复登录态刷新",
			},
		},
	}
	frameCh <- summaryStreamFrame{
		Updates: map[string]trajectorySummary{
			"conv-main": {
				TrajectoryID:                    "traj-main",
				Status:                          "CASCADE_RUN_STATUS_IDLE",
				NotFullyIdle:                    false,
				LatestExecutorTerminationReason: "EXECUTOR_TERMINATION_REASON_USER_CANCELED",
				Summary:                         "修复登录态刷新",
			},
		},
	}
	select {
	case n := <-noteCh:
		t.Fatalf("USER_CANCELED should not notify, got %+v", n)
	case <-time.After(80 * time.Millisecond):
	}
}

func writeTestAPNSKey(t *testing.T, dir string) (string, *ecdsa.PublicKey) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "AuthKey_TESTKEY123.p8")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(keyPath, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return keyPath, &priv.PublicKey
}

func TestAPNSJWTAndDeliveryAndPruning(t *testing.T) {
	dir := t.TempDir()
	keyPath, pub := writeTestAPNSKey(t, dir)

	var (
		mu          sync.Mutex
		gotAuth     string
		gotTopic    string
		gotPushType string
		gotPath     string
		gotPayload  map[string]any
		respStatus  = http.StatusOK
		respBody    = ""
	)
	apnsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("authorization")
		gotTopic = r.Header.Get("apns-topic")
		gotPushType = r.Header.Get("apns-push-type")
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		st := respStatus
		rb := respBody
		mu.Unlock()
		w.WriteHeader(st)
		if rb != "" {
			_, _ = w.Write([]byte(rb))
		}
	}))
	defer apnsSrv.Close()

	store, err := NewAPNSStore(filepath.Join(dir, "apns-devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	apnsSender, err := NewAPNSSender(APNSConfig{
		KeyPath:  keyPath,
		KeyID:    "TESTKEY123",
		TeamID:   "TEAM987654",
		BundleID: "com.antigravity.mobile",
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	apnsSender.client = apnsSrv.Client()
	apnsSender.baseURL = apnsSrv.URL

	// Verify ES256 provider JWT signature with public key
	tok, err := apnsSender.providerJWT()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("malformed APNs JWT: %s", tok)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("bad ES256 signature len=%d err=%v", len(sig), err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("APNs provider JWT ES256 verification failed")
	}

	// Wire into Handler & Sender (0 Web Push subs, 1 APNs device)
	vapid, _ := LoadOrCreateVAPID(filepath.Join(dir, "vapid.json"))
	webStore, _ := NewStore(filepath.Join(dir, "subs.json"))
	sender := NewSender(vapid, webStore).WithAPNS(apnsSender)
	mux := http.NewServeMux()
	NewHandler(vapid, webStore, sender).Register(mux)

	devToken := strings.Repeat("ab", 32) // 64 hex chars
	regReq := httptest.NewRequest(http.MethodPost, APNSRegisterPath, strings.NewReader(`{"token":"`+devToken+`","sandbox":true,"label":"iPhone 16 Pro"}`))
	regReq.Host = "mac.ngrok.ydlims.net:8444"
	regReq.Header.Set("Origin", "https://mac.ngrok.ydlims.net:8444")
	recReg := httptest.NewRecorder()
	mux.ServeHTTP(recReg, regReq)
	if recReg.Code != http.StatusOK || store.Count() != 1 {
		t.Fatalf("APNs register failed: code=%d body=%s count=%d", recReg.Code, recReg.Body.String(), store.Count())
	}
	if sender.SubscriberCount() != 1 {
		t.Fatalf("SubscriberCount() = %d, want 1", sender.SubscriberCount())
	}

	// Trigger test APNs push via HTTP handler
	testReq := httptest.NewRequest(http.MethodPost, APNSTestPath, strings.NewReader(`{"token":"`+devToken+`","url":"/c/abc-123"}`))
	testReq.Host = "mac.ngrok.ydlims.net:8444"
	testReq.Header.Set("Origin", "https://mac.ngrok.ydlims.net:8444")
	recTest := httptest.NewRecorder()
	mux.ServeHTTP(recTest, testReq)
	if recTest.Code != http.StatusOK {
		t.Fatalf("APNs test failed: code=%d body=%s", recTest.Code, recTest.Body.String())
	}

	mu.Lock()
	if !strings.HasPrefix(gotAuth, "bearer ") || gotTopic != "com.antigravity.mobile" || gotPushType != "alert" || gotPath != "/3/device/"+devToken {
		t.Fatalf("unexpected APNs request: auth=%q topic=%q pushType=%q path=%q", gotAuth, gotTopic, gotPushType, gotPath)
	}
	if gotPayload["url"] != "/c/abc-123" {
		t.Fatalf("unexpected APNs url payload: %+v", gotPayload)
	}
	// Simulate 410 Gone -> Broadcast should auto-prune the stale token
	respStatus = http.StatusGone
	respBody = `{"reason":"Unregistered"}`
	mu.Unlock()

	sent, _ := sender.Broadcast(context.Background(), Notification{Title: "Done", Body: "Finished", URL: "/c/abc-123"})
	if sent != 0 {
		t.Fatalf("expected 0 sent on 410, got %d", sent)
	}
	if store.Count() != 0 {
		t.Fatalf("expected stale token to be pruned on 410, count=%d", store.Count())
	}
}
