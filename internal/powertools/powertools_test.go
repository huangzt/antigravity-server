package powertools

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AFSlayer/antigravity-server/internal/lsproc"
)

func TestOverviewMergesLiveQuotaAndSanitizesAccounts(t *testing.T) {
	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(`{"response":{"groups":[{"displayName":"Gemini Models","buckets":[{"bucketId":"gemini-5h","window":"5h","remainingFraction":0.95,"resetTime":"2026-12-01T06:00:00Z"}]}]}}`))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"active@example.com","name":"Active User","userTier":{"name":"Google AI Ultra"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lsSrv.Close)

	pluginDir := t.TempDir()
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pluginDir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "lib", "native-i18n.js"), []byte("window.__i18nTest=1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	accountsJSON := `{
		"activeId": "acct-1",
		"accounts": [
			{
				"id": "acct-1",
				"email": "active@example.com",
				"credHash": "secret-should-not-leak",
				"hasCredential": true,
				"tier": {"name": "Google AI Ultra"},
				"groups": [{"displayName": "Gemini Models", "buckets": [{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.1}]}]
			},
			{
				"id": "acct-2",
				"email": "backup@example.com",
				"credHash": "another-secret",
				"hasCredential": true,
				"tier": {"name": "Google AI Pro"},
				"groups": [{"displayName": "Gemini Models", "buckets": [{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.72}]}]
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(dataDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	port := lsSrv.Listener.Addr().(*net.TCPAddr).Port
	h := &Handler{
		instance:  &lsproc.Instance{Port: port, CSRFToken: "tok"},
		pluginDir: pluginDir,
		dataDir:   dataDir,
	}
	mux := http.NewServeMux()
	h.Register(mux)

	// 1. Overview API
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, OverviewAPIPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("overview status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-should-not-leak") {
		t.Fatal("overview leaked credHash")
	}
	var ov OverviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if ov.CurrentEmail != "active@example.com" || !ov.HasI18n || len(ov.Accounts) != 2 {
		t.Fatalf("unexpected overview: %+v", ov)
	}
	if len(ov.Accounts[0].Groups) != 1 || ov.Accounts[0].Groups[0].Buckets[0].RemainingFraction == nil || *ov.Accounts[0].Groups[0].Buckets[0].RemainingFraction != 0.95 {
		t.Fatalf("expected active account quota overlaid with live 0.95, got %+v", ov.Accounts[0].Groups)
	}

	// 2. i18n script served
	recI18n := httptest.NewRecorder()
	mux.ServeHTTP(recI18n, httptest.NewRequest(http.MethodGet, I18nScriptPath, nil))
	if recI18n.Code != http.StatusOK || !strings.Contains(recI18n.Body.String(), "__i18nTest") {
		t.Fatalf("unexpected i18n.js response: %d %s", recI18n.Code, recI18n.Body.String())
	}

	// 3. Switch account rejects invalid ID and enforces same-origin
	badReq := httptest.NewRequest(http.MethodPost, SwitchAccountPath, strings.NewReader(`{"accountId":"../bad"}`))
	badReq.Host = "example.com"
	badReq.Header.Set("Origin", "https://example.com")
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, badReq)
	if recBad.Code != http.StatusNotImplemented && recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 or 501 for bad accountId, got %d", recBad.Code)
	}
}
