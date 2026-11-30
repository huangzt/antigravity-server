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
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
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

func TestWatcherNotifiesApprovalAndCompletion(t *testing.T) {
	var stateMu sync.Mutex
	notFullyIdle := false
	curStatus := "CASCADE_RUN_STATUS_IDLE"
	curStepCount := 1
	termReason := ""
	var waitingSteps []map[string]any

	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stateMu.Lock()
		nfi, st, sc, reason := notFullyIdle, curStatus, curStepCount, termReason
		ws := append([]map[string]any(nil), waitingSteps...)
		stateMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					"conv-main": map[string]any{
						"trajectoryId":                    "traj-main",
						"status":                          st,
						"notFullyIdle":                    nfi,
						"summary":                         "修复登录态刷新",
						"stepCount":                       sc,
						"latestExecutorTerminationReason": reason,
						"waitingSteps":                    ws,
					},
					"conv-sub": map[string]any{
						"trajectoryId": "traj-sub",
						"status":       st,
						"notFullyIdle": nfi,
						"summary":      "子代理任务",
						"stepCount":    sc,
						"trajectoryMetadata": map[string]any{
							"parentConversationId": "conv-main",
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lsSrv.Close)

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
	w := NewWatcher(&lsproc.Instance{Port: port, CSRFToken: "tok"}, sender, time.Hour)

	ctx := context.Background()
	// 1. Cold-start seed -> no notification
	w.pollOnce(ctx)
	select {
	case n := <-noteCh:
		t.Fatalf("unexpected notification on cold start: %+v", n)
	default:
	}

	// 2. Running + official waitingSteps (runCommand) -> exact official wording + /c/conv-main URL
	stateMu.Lock()
	notFullyIdle = true
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curStepCount = 2
	waitingSteps = []map[string]any{
		{
			"stepIndex": 2,
			"step": map[string]any{
				"type":   "CORTEX_STEP_TYPE_RUN_COMMAND",
				"status": "CORTEX_STEP_STATUS_WAITING",
				"runCommand": map[string]any{
					"commandLine": "rm -rf dist",
				},
			},
		},
	}
	stateMu.Unlock()
	w.pollOnce(ctx)

	select {
	case n := <-noteCh:
		if n.Title != "Requesting your permission in Terminal:" || n.Body != "Command: rm -rf dist" {
			t.Fatalf("unexpected approval notification: %+v", n)
		}
		if n.URL != "/c/conv-main" || n.CascadeID != "conv-main" {
			t.Fatalf("expected /c/conv-main deep link, got %+v", n)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for approval notification")
	}

	// Polling again at same stepIndex should NOT duplicate
	w.pollOnce(ctx)
	select {
	case n := <-noteCh:
		t.Fatalf("unexpected duplicate notification: %+v", n)
	case <-time.After(50 * time.Millisecond):
	}

	// 3. Running -> Idle with USER_CANCELED -> suppressed (matching official Gab)
	stateMu.Lock()
	notFullyIdle = false
	curStatus = "CASCADE_RUN_STATUS_IDLE"
	termReason = "EXECUTOR_TERMINATION_REASON_USER_CANCELED"
	waitingSteps = nil
	stateMu.Unlock()
	w.pollOnce(ctx)
	select {
	case n := <-noteCh:
		t.Fatalf("expected USER_CANCELED to suppress completion notification, got %+v", n)
	case <-time.After(50 * time.Millisecond):
	}

	// 4. Running -> normal Idle -> official "Antigravity" / "Agent finished: ..." + /c/conv-main URL (subagent suppressed)
	stateMu.Lock()
	notFullyIdle = true
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	termReason = ""
	stateMu.Unlock()
	w.pollOnce(ctx)

	stateMu.Lock()
	notFullyIdle = false
	curStatus = "CASCADE_RUN_STATUS_IDLE"
	curStepCount = 5
	stateMu.Unlock()
	w.pollOnce(ctx)

	select {
	case n := <-noteCh:
		if n.Title != "Antigravity" || n.Body != "Agent finished: 修复登录态刷新" {
			t.Fatalf("unexpected completion notification: %+v", n)
		}
		if n.URL != "/c/conv-main" || n.CascadeID != "conv-main" {
			t.Fatalf("expected /c/conv-main deep link, got %+v", n)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for completion notification")
	}
}
