package powertools

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestContextEndpointValidatesAndParsesPowertoolsData(t *testing.T) {
	pluginDir := t.TempDir()
	appDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pluginDir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}

	h := &Handler{
		pluginDir:  pluginDir,
		appDataDir: appDir,
		ctxCache:   make(map[string]cachedContext),
	}
	mux := http.NewServeMux()
	h.Register(mux)

	// Invalid conversationId rejected with 400.
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, ContextAPIPath+"?conversationId=../escape", nil))
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid conversationId, got %d", recBad.Code)
	}

	// Missing session-parser.mjs gracefully returns available=false.
	recMiss := httptest.NewRecorder()
	mux.ServeHTTP(recMiss, httptest.NewRequest(http.MethodGet, ContextAPIPath+"?conversationId=conv-123", nil))
	if recMiss.Code != http.StatusOK || !strings.Contains(recMiss.Body.String(), `"available":false`) {
		t.Fatalf("expected available:false when parser missing, got %d %s", recMiss.Code, recMiss.Body.String())
	}

	// Mock session-parser.mjs returns exact Powertools contextWindow payload without children bloat.
	mockParser := `export function parseSessionData(id) {
		return {
			conversationId: id,
			modelName: "Gemini 4 Neon (High)",
			contextWindow: {
				usedTokens: 80121,
				maxTokens: 512000,
				usedPercent: 15.6,
				freePercent: 84.4,
				compactedPending: false,
				compactions: 1,
				source: "provider-usage",
				inputTokens: 22038,
				cacheReadTokens: 58083,
				outputTokens: 987,
				categories: [
					{ key: "group-0", label: "System Prompt", tokens: 3286, percent: 0.6, tone: "active", children: [{ label: "big", tokens: 3286 }] },
					{ key: "free", label: "剩余空间", tokens: 431879, percent: 84.4, tone: "free" }
				]
			}
		};
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "lib", "session-parser.mjs"), []byte(mockParser), 0o644); err != nil {
		t.Fatal(err)
	}

	recOK := httptest.NewRecorder()
	mux.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, ContextAPIPath+"?conversationId=conv-123", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", recOK.Code, recOK.Body.String())
	}
	body := recOK.Body.String()
	if !strings.Contains(body, `"available":true`) || !strings.Contains(body, `"usedTokens":80121`) || !strings.Contains(body, `"usedPercent":15.6`) {
		t.Fatalf("unexpected context payload: %s", body)
	}
	if strings.Contains(body, `"children"`) {
		t.Fatalf("expected children stripped from context payload: %s", body)
	}
	if !strings.Contains(body, `"telemetry"`) || !strings.Contains(body, `"subagents"`) {
		t.Fatalf("expected telemetry and subagents fields in context payload: %s", body)
	}
}

func TestClientScriptUsesStandaloneMultilingualHub(t *testing.T) {
	if strings.Contains(clientScript, "#agy-pt-pill") {
		t.Fatal("client.js should not inject a floating top-bar #agy-pt-pill")
	}
	if strings.Contains(clientScript, "__agyCustomPluginsSection") {
		t.Fatal("client.js should keep official Settings > Appearance untouched")
	}
	if strings.Contains(clientScript, "agy-pt-account-trigger") {
		t.Fatal("client.js should not render redundant composer account button when top-bar hub trigger exists")
	}
	for _, want := range []string{
		"__agyPowertoolsComposerSlot",
		"__agyOpenEnhanceHub",
		"agy-pt-header-btn",
		"agy-pt-hub-trigger",
		"agy-pt-lang-select",
		"agy-pt-quota-trigger",
		"agy-dual-quota-ring",
		"agy-pt-plan-mini",
		"agy-pt-quota-pace",
		"agy-pt-ctx-tabs",
		"agy-pt-session-stats",
		"agy-pt-sidebar-limit-select",
		"__agySidebarItemsWrap",
		"context-usage-indicator",
		`"zh-CN"`,
		`"zh-TW"`,
		`"en"`,
		`"ja"`,
		`"ko"`,
		`"fr"`,
		`"de"`,
		`"es"`,
		`"pt-BR"`,
		`"ru"`,
		`"vi"`,
		`"tr"`,
		`"th"`,
		"agy-pt-toggle-gemini-only",
	} {
		if !strings.Contains(clientScript, want) {
			t.Fatalf("client.js missing expected symbol %q", want)
		}
	}
}

func TestLocalePackAndZhTWEndpoints(t *testing.T) {
	pluginDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pluginDir, "lib", "locales"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "lib", "zh-tw.mjs"), []byte("export function toZhTw(s){return s;}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mockIndex := `export function getLocalePack(lang){ if (lang === 'ja') return { lang: 'ja', entries: { Settings: '設定' }, uiEntries: {}, patterns: [] }; if (lang === 'th') return { lang: 'th', entries: { Settings: 'การตั้งค่า' }, uiEntries: {}, patterns: [] }; return null; }`
	indexPath := filepath.Join(pluginDir, "lib", "locales", "index.mjs")
	if err := os.WriteFile(indexPath, []byte(mockIndex), 0o644); err != nil {
		t.Fatal(err)
	}

	h := &Handler{pluginDir: pluginDir, localeCache: make(map[string]cachedLocale)}
	mux := http.NewServeMux()
	h.Register(mux)

	// Invalid lang returns 400.
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, LocaleAPIPath+"?lang=../bad", nil))
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad lang, got %d", recBad.Code)
	}

	// Valid pack lang returns pack JSON (including newly added Thai 'th').
	recJA := httptest.NewRecorder()
	mux.ServeHTTP(recJA, httptest.NewRequest(http.MethodGet, LocaleAPIPath+"?lang=ja", nil))
	if recJA.Code != http.StatusOK || !strings.Contains(recJA.Body.String(), `"設定"`) {
		t.Fatalf("unexpected ja locale response: %d %s", recJA.Code, recJA.Body.String())
	}
	recTH := httptest.NewRecorder()
	mux.ServeHTTP(recTH, httptest.NewRequest(http.MethodGet, LocaleAPIPath+"?lang=th", nil))
	if recTH.Code != http.StatusOK || !strings.Contains(recTH.Body.String(), `"การตั้งค่า"`) {
		t.Fatalf("unexpected th locale response: %d %s", recTH.Code, recTH.Body.String())
	}

	// Updating index.mjs with a newer mtime invalidates localeCache automatically.
	updatedIndex := `export function getLocalePack(lang){ return lang === 'ja' ? { lang: 'ja', entries: { Settings: '環境設定' }, uiEntries: {}, patterns: [] } : null; }`
	if err := os.WriteFile(indexPath, []byte(updatedIndex), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(indexPath, future, future); err != nil {
		t.Fatal(err)
	}
	recJA2 := httptest.NewRecorder()
	mux.ServeHTTP(recJA2, httptest.NewRequest(http.MethodGet, LocaleAPIPath+"?lang=ja", nil))
	if recJA2.Code != http.StatusOK || !strings.Contains(recJA2.Body.String(), `"環境設定"`) {
		t.Fatalf("expected mtime-invalidated ja locale pack, got: %d %s", recJA2.Code, recJA2.Body.String())
	}

	// zh-tw.js exposes globalThis.__agyToZhTw without ESM export syntax.
	recTW := httptest.NewRecorder()
	mux.ServeHTTP(recTW, httptest.NewRequest(http.MethodGet, ZhTWScriptPath, nil))
	if recTW.Code != http.StatusOK || !strings.Contains(recTW.Body.String(), "__agyToZhTw") || strings.Contains(recTW.Body.String(), "export function") {
		t.Fatalf("unexpected zh-tw.js response: %d %s", recTW.Code, recTW.Body.String())
	}
}

func TestOverviewReadsPowertoolsSettingsDefaults(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "settings.json"), []byte(`{"hideClaudeQuota":true,"sidebarProjectLimit":10}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &Handler{dataDir: dataDir}
	hideClaude, sidebarLimit := h.readPowertoolsSettingsDefaults()
	if !hideClaude {
		t.Fatal("expected hideClaudeQuota=true from settings.json")
	}
	if sidebarLimit != 10 {
		t.Fatalf("expected sidebarProjectLimit=10 from settings.json, got %d", sidebarLimit)
	}
}

func TestEffectsScriptEmbeddedAndServedWithClient(t *testing.T) {
	for _, want := range []string{
		"__agyPowertoolsEffects",
		"composerWorkingBeam: true",
		"composerQuotaHalo: true",
		"sidebarRunningBeam: true",
		"agy-quota-halo-svg",
		`preserveAspectRatio="none"`,
		"agy-sb-beam-layer",
	} {
		if !strings.Contains(effectsScript, want) {
			t.Fatalf("effects.js missing %q", want)
		}
	}
	h := &Handler{}
	mux := http.NewServeMux()
	h.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ClientScriptPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for client.js, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "__agyPowertoolsEffects") || !strings.Contains(body, "__agyPowertoolsMobileLoaded") {
		t.Fatal("combined client.js response must contain both effects.js and client.js")
	}
	if !strings.Contains(body, "agy-copy-project-path-item") {
		t.Fatal("client.js should include Copy Project Path menu injection")
	}
}

func TestProjectsEndpointDecodesFileURIs(t *testing.T) {
	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			_, _ = w.Write([]byte(`{"projectIds":["proj-1"]}`))
		case strings.HasSuffix(r.URL.Path, "/ReadProject"):
			_, _ = w.Write([]byte(`{"project":{"id":"proj-1","name":"测试项目","projectResources":{"resources":[{"folderUri":"file:///Users/alice/Desktop/%E6%B5%8B%E8%AF%95%E9%A1%B9%E7%9B%AE"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lsSrv.Close)

	port := lsSrv.Listener.Addr().(*net.TCPAddr).Port
	h := &Handler{instance: &lsproc.Instance{Port: port, CSRFToken: "tok"}}
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ProjectsAPIPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("projects status=%d body=%s", rec.Code, rec.Body.String())
	}
	var parsed struct {
		Projects []ProjectPathView `json:"projects"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Projects) != 1 || parsed.Projects[0].Path != "/Users/alice/Desktop/测试项目" || parsed.Projects[0].Name != "测试项目" {
		t.Fatalf("unexpected projects: %+v", parsed.Projects)
	}
}

func TestNetworkPingAndSingleUseHandoff(t *testing.T) {
	sessionsIssued := 0
	h := &Handler{
		publicURL:  "https://mac.example.com:8444",
		listenPort: 8765,
		sessionStarter: func(w http.ResponseWriter, r *http.Request) error {
			sessionsIssued++
			http.SetCookie(w, &http.Cookie{Name: "agy_session", Value: "issued-session", Path: "/"})
			return nil
		},
		handoffs: make(map[string]handoffEntry),
	}
	mux := http.NewServeMux()
	h.Register(mux)

	if !IsPublicPath(PingAPIPath) || !IsPublicPath(HandoffRedeemPath) || IsPublicPath(NetworkAPIPath) || IsPublicPath(HandoffAPIPath) {
		t.Fatal("unexpected IsPublicPath policy")
	}

	// 1. Ping returns CORS + Private-Network headers
	recPing := httptest.NewRecorder()
	mux.ServeHTTP(recPing, httptest.NewRequest(http.MethodGet, PingAPIPath, nil))
	if recPing.Code != http.StatusOK || recPing.Header().Get("Access-Control-Allow-Private-Network") != "true" {
		t.Fatalf("unexpected ping response: %d headers=%v", recPing.Code, recPing.Header())
	}

	// 2. Network discovery includes publicUrl and listenPort
	recNet := httptest.NewRecorder()
	mux.ServeHTTP(recNet, httptest.NewRequest(http.MethodGet, NetworkAPIPath, nil))
	if recNet.Code != http.StatusOK || !strings.Contains(recNet.Body.String(), "https://mac.example.com:8444") {
		t.Fatalf("unexpected network response: %d %s", recNet.Code, recNet.Body.String())
	}

	// 3. Create single-use handoff token & redeem once; second redemption must not issue a session
	createReq := httptest.NewRequest(http.MethodPost, HandoffAPIPath, strings.NewReader(`{"next":"/c/abc-123"}`))
	createReq.Host = "mac.example.com:8444"
	createReq.Header.Set("Origin", "https://mac.example.com:8444")
	recCreate := httptest.NewRecorder()
	mux.ServeHTTP(recCreate, createReq)
	if recCreate.Code != http.StatusOK {
		t.Fatalf("handoff create status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil || created.Token == "" {
		t.Fatalf("expected non-empty handoff token, got %s", recCreate.Body.String())
	}

	recRedeem1 := httptest.NewRecorder()
	mux.ServeHTTP(recRedeem1, httptest.NewRequest(http.MethodGet, HandoffRedeemPath+"?t="+created.Token+"&next=/c/abc-123", nil))
	if recRedeem1.Code != http.StatusFound || recRedeem1.Header().Get("Location") != "/c/abc-123" || sessionsIssued != 1 {
		t.Fatalf("first redeem failed: code=%d loc=%s sessions=%d", recRedeem1.Code, recRedeem1.Header().Get("Location"), sessionsIssued)
	}

	// Replay attempt must not issue another session
	recRedeem2 := httptest.NewRecorder()
	mux.ServeHTTP(recRedeem2, httptest.NewRequest(http.MethodGet, HandoffRedeemPath+"?t="+created.Token+"&next=/c/abc-123", nil))
	if sessionsIssued != 1 {
		t.Fatalf("expected single-use handoff token to block replay, sessions=%d", sessionsIssued)
	}
}

func TestResolveSubscriptionIdentityAndOverviewTierMultiplier(t *testing.T) {
	cases := []struct {
		name           string
		tier           tierInfo
		wantShort      string
		wantLabel      string
		wantStyle      string
		wantMultiplier int
	}{
		{
			name: "ultra 20x from upgradeSubscriptionText",
			tier: tierInfo{
				ID:                      "g1-ultra-tier",
				Name:                    "Google AI Ultra",
				Description:             "Google AI Ultra",
				UpgradeSubscriptionText: "You are subscribed to the best Google AI plan.",
			},
			wantShort:      "Ultra 20x",
			wantLabel:      "Google AI Ultra 20x",
			wantStyle:      "ultra20",
			wantMultiplier: 20,
		},
		{
			name: "ultra 5x from upgradeSubscriptionUri",
			tier: tierInfo{
				ID:                     "g1-ultra-tier",
				Name:                   "Google AI Ultra",
				UpgradeSubscriptionURI: "https://one.google.com/ai-ultra",
			},
			wantShort:      "Ultra 5x",
			wantLabel:      "Google AI Ultra 5x",
			wantStyle:      "ultra5",
			wantMultiplier: 5,
		},
		{
			name: "ultra 5x from explicit multiplier",
			tier: tierInfo{
				ID:         "g1-ultra-tier",
				Name:       "Google AI Ultra",
				Multiplier: 5,
			},
			wantShort:      "Ultra 5x",
			wantLabel:      "Google AI Ultra 5x",
			wantStyle:      "ultra5",
			wantMultiplier: 5,
		},
		{
			name: "ultra unknown multiplier",
			tier: tierInfo{
				ID:   "g1-ultra-tier",
				Name: "Google AI Ultra",
			},
			wantShort:      "Ultra",
			wantLabel:      "Google AI Ultra",
			wantStyle:      "ultra",
			wantMultiplier: 0,
		},
		{
			name: "pro plan",
			tier: tierInfo{
				ID:   "g1-pro-tier",
				Name: "Google AI Pro",
			},
			wantShort:      "Pro",
			wantLabel:      "Google AI Pro",
			wantStyle:      "pro",
			wantMultiplier: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveSubscriptionIdentity(tc.tier)
			if got.ShortLabel != tc.wantShort || got.Label != tc.wantLabel || got.Style != tc.wantStyle || got.Multiplier != tc.wantMultiplier {
				t.Fatalf("resolveSubscriptionIdentity(%+v) = %+v, want short=%q label=%q style=%q mult=%d",
					tc.tier, got, tc.wantShort, tc.wantLabel, tc.wantStyle, tc.wantMultiplier)
			}
		})
	}

	// Verify buildOverview preserves stored enrichment when live GetUserStatus omits upgradeSubscriptionText.
	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(`{"response":{"groups":[{"displayName":"Gemini Models","buckets":[{"bucketId":"gemini-5h","window":"5h","remainingFraction":0.88}]}]}}`))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"u20@example.com","name":"Ultra User","userTier":{"id":"g1-ultra-tier","name":"Google AI Ultra"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(lsSrv.Close)

	dataDir := t.TempDir()
	accountsJSON := `{
		"activeId": "acct-u20",
		"accounts": [
			{
				"id": "acct-u20",
				"email": "u20@example.com",
				"hasCredential": true,
				"tier": {
					"id": "g1-ultra-tier",
					"name": "Google AI Ultra",
					"upgradeSubscriptionText": "You are subscribed to the best Google AI plan."
				},
				"groups": []
			},
			{
				"id": "acct-u5",
				"email": "u5@example.com",
				"hasCredential": true,
				"tier": {
					"id": "g1-ultra-tier",
					"name": "Google AI Ultra",
					"upgradeSubscriptionUri": "https://one.google.com/upgrade"
				},
				"groups": []
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(dataDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	port := lsSrv.Listener.Addr().(*net.TCPAddr).Port
	h := &Handler{
		instance: &lsproc.Instance{Port: port, CSRFToken: "tok"},
		dataDir:  dataDir,
	}
	mux := http.NewServeMux()
	h.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, OverviewAPIPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("overview status=%d body=%s", rec.Code, rec.Body.String())
	}
	var ov OverviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if ov.CurrentPlan != "Google AI Ultra 20x" || ov.CurrentPlanShort != "Ultra 20x" || ov.CurrentPlanStyle != "ultra20" || ov.CurrentPlanMultiplier != 20 {
		t.Fatalf("unexpected current plan fields: %+v", ov)
	}
	if len(ov.Accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(ov.Accounts))
	}
	if ov.Accounts[0].TierShort != "Ultra 20x" || ov.Accounts[0].TierStyle != "ultra20" || ov.Accounts[0].TierMultiplier != 20 {
		t.Fatalf("unexpected active account tier: %+v", ov.Accounts[0])
	}
	if ov.Accounts[1].TierShort != "Ultra 5x" || ov.Accounts[1].TierStyle != "ultra5" || ov.Accounts[1].TierMultiplier != 5 {
		t.Fatalf("unexpected backup account tier: %+v", ov.Accounts[1])
	}
}

func TestComposerWorkingBeamSubagentDetection(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not available")
	}
	script := `
const vm = require("vm");
const assert = require("assert");
const fs = require("fs");

const effectsSrc = fs.readFileSync("files/effects.js", "utf8");
const clientSrc = fs.readFileSync("files/client.js", "utf8");

let summaries = {};
let liveSnap = null;
const reduxStore = {
  getState: () => ({ trajectorySummaries: { summaries } }),
  subscribe: () => () => {}
};

const ctx = vm.createContext({
  console,
  setTimeout,
  clearTimeout,
  setInterval: () => 0,
  clearInterval: () => {},
  requestAnimationFrame: () => 0,
  cancelAnimationFrame: () => {},
  URL,
  URLSearchParams,
  localStorage: { getItem: () => null, setItem: () => {} },
  location: { pathname: "/c/main-1", href: "https://example.test/c/main-1", origin: "https://example.test" },
  navigator: { userAgent: "Mozilla/5.0" },
  matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
  getComputedStyle: () => ({ position: "relative", borderRadius: "16px", backgroundColor: "rgb(20,20,20)", color: "rgb(66,133,244)" }),
  fetch: () => Promise.resolve({ ok: false, json: () => Promise.resolve({}) }),
  document: {
    readyState: "loading",
    documentElement: { classList: { contains: () => true }, setAttribute() {}, removeAttribute() {}, style: { setProperty() {} } },
    body: { classList: { contains: () => true }, appendChild() {}, removeChild() {} },
    head: { appendChild() {} },
    getElementById: () => null,
    querySelector: () => null,
    querySelectorAll: () => [],
    createElement: () => ({ style: {}, setAttribute() {}, appendChild() {}, getContext: () => null }),
    addEventListener() {}
  },
  addEventListener() {}
});
ctx.window = ctx;
ctx.globalThis = ctx;
ctx.__agyFiber = {
  store: () => reduxStore,
  agentState: (_el, cid) => liveSnap ? { provider: { getState: () => liveSnap, subscribe: () => () => {} }, state: liveSnap } : null
};

vm.runInContext(effectsSrc, ctx);
vm.runInContext(clientSrc, ctx);

const api = ctx.__agyPowertoolsExec;
assert.ok(api && typeof api.evalComposerRunning === "function", "__agyPowertoolsExec must be exposed");

// 1. Main running (status: 2) -> true
summaries = { "main-1": { status: 2, notFullyIdle: false } };
liveSnap = { conversationId: "main-1", status: 2, executorMetadata: { terminationReason: 0 } };
assert.strictEqual(api.evalComposerRunning("main-1"), true, "main status=2 must be running");

// 2. Main idle (status: 1, tr=4) + notFullyIdle ONLY on Redux summary + real subagent running -> true
summaries = {
  "main-1": { status: 1, notFullyIdle: true, terminationReason: 4 },
  "sub-1": { parentConversationId: "main-1", nestingDepth: 1, status: 2, trajectoryMetadata: { subagentSpec: { role: "Researcher" } } }
};
liveSnap = { conversationId: "main-1", status: 1, executorMetadata: { terminationReason: 4 } };
assert.strictEqual(api.evalComposerRunning("main-1"), true, "active real subagent must light beam");
const discovered = api.discoverSubagents("main-1");
assert.strictEqual(discovered.metaById["sub-1"].status, "running", "numeric status=2 subagent must report running");

// 3. Main idle with terminal terminationReason=2 + active background real subagent -> true
summaries = {
  "main-1": { status: 1, notFullyIdle: false, terminationReason: 2 },
  "sub-bg": { parentConversationId: "main-1", nestingDepth: 1, status: 2 }
};
liveSnap = { conversationId: "main-1", status: 1, executorMetadata: { terminationReason: 2 } };
assert.strictEqual(api.evalComposerRunning("main-1"), true, "active background subagent must light beam even when main has terminal reason");
assert.strictEqual(api.runningSidebarStatus("main-1"), "running", "sidebar status must reflect active subagent");

// 4. Nested grandchild subagent (grandchild -> sub-done -> main-1) -> true
summaries = {
  "main-1": { status: 1, terminationReason: 4 },
  "sub-mid": { parentConversationId: "main-1", nestingDepth: 1, status: 1 },
  "sub-grand": { parentConversationId: "sub-mid", nestingDepth: 2, status: 4 }
};
liveSnap = { conversationId: "main-1", status: 1, executorMetadata: { terminationReason: 4 } };
assert.strictEqual(api.evalComposerRunning("main-1"), true, "nested grandchild subagent must light beam");
assert.strictEqual(api.runningSidebarStatus("main-1"), "waiting", "waiting grandchild must surface waiting status on sidebar");

// 5. Main idle + ONLY /btw side question running (both notFullyIdle=false and true) -> main composer beam false, sidebar true
summaries = {
  "main-1": { status: 1, notFullyIdle: false, terminationReason: 4 },
  "sq-1": { trajectoryType: 22, baseTrajectoryIdentifier: { identifier: { value: "main-1" } }, status: 2 }
};
liveSnap = { conversationId: "main-1", status: 1, executorMetadata: { terminationReason: 4 } };
assert.strictEqual(api.evalComposerRunning("main-1"), false, "/btw side question alone must NOT light main composer beam");
assert.strictEqual(api.runningSidebarStatus("main-1"), "running", "sidebar still tracks active /btw");
summaries["main-1"].notFullyIdle = true;
assert.strictEqual(api.evalComposerRunning("main-1"), false, "/btw side question alone must NOT light main composer beam even with notFullyIdle=true");

// 6. Main idle + stale notFullyIdle=true + terminal reason=2 (no active subagents) -> false
summaries = { "main-1": { status: 1, notFullyIdle: true, terminationReason: 2 } };
liveSnap = { conversationId: "main-1", status: 1, executorMetadata: { terminationReason: 2 } };
assert.strictEqual(api.evalComposerRunning("main-1"), false, "stale notFullyIdle with terminal reason must NOT light beam");

// 7. Main idle + real background task (notFullyIdle=true, non-terminal reason=4, no /btw) -> true
summaries = { "main-1": { status: 1, notFullyIdle: true, terminationReason: 4 } };
liveSnap = { conversationId: "main-1", status: 1, executorMetadata: { terminationReason: 4 } };
assert.strictEqual(api.evalComposerRunning("main-1"), true, "notFullyIdle on Redux summary with non-terminal reason must light beam");

// 8. Subagent finished -> false
summaries = {
  "main-1": { status: 1, notFullyIdle: false, terminationReason: 4 },
  "sub-1": { parentConversationId: "main-1", nestingDepth: 1, status: 1 }
};
liveSnap = { conversationId: "main-1", status: 1, executorMetadata: { terminationReason: 4 } };
assert.strictEqual(api.evalComposerRunning("main-1"), false, "finished subagent must turn beam off");

// 9. Sidebar beam must ONLY apply to outer .agy-sidebar-row, NEVER to inner overlay <a href="/c/...">
summaries = {
  "main-1": { status: 1, terminationReason: 4 },
  "sub-1": { parentConversationId: "main-1", nestingDepth: 1, status: 2 }
};
const innerAnchor = {
  tagName: "A",
  attrs: { href: "/c/main-1", class: "absolute inset-0" },
  children: [],
  getAttribute(k) { return this.attrs[k] ?? null; },
  setAttribute(k, v) { this.attrs[k] = String(v); },
  removeAttribute(k) { delete this.attrs[k]; },
  querySelector: () => null,
  querySelectorAll: () => [],
  closest(sel) {
    if (sel.includes(".agy-sidebar-row")) return outerRow;
    return null;
  }
};
const outerRow = {
  tagName: "DIV",
  attrs: { "data-testid": "conversation-row-sidebar", "data-cascade-id": "main-1", class: "relative agy-sidebar-row" },
  children: [innerAnchor],
  firstChild: innerAnchor,
  getAttribute(k) { return this.attrs[k] ?? null; },
  setAttribute(k, v) { this.attrs[k] = String(v); },
  removeAttribute(k) { delete this.attrs[k]; },
  querySelector(sel) {
    if (sel === 'a[href^="/c/"]') return innerAnchor;
    if (sel === '[data-agy-powertools-root="sidebar-beam"]') return this.children.find(c => c._beam) || null;
    return null;
  },
  querySelectorAll: () => [],
  insertBefore(el) { el._beam = true; this.children.unshift(el); this.firstChild = el; },
  closest: () => null
};
ctx.document.querySelectorAll = (sel) => {
  if (sel === ".agy-sidebar-row" || sel === '[data-testid^="conversation-row-"]') return [outerRow];
  if (sel.includes('a[href^="/c/"]')) return [innerAnchor];
  return [];
};
ctx.document.createElement = () => {
  const el = { style: {}, attrs: {}, setAttribute(k, v) { this.attrs[k] = v; }, appendChild() {}, getContext: () => null };
  Object.defineProperty(el, "innerHTML", { set() { this.firstChild = { _beam: true, remove() {} }; } });
  return el;
};
ctx.__agyPowertoolsEffects.sync();
assert.strictEqual(outerRow.getAttribute("data-agy-sb-running"), "true", "outer .agy-sidebar-row must receive sidebar beam");
assert.strictEqual(innerAnchor.getAttribute("data-agy-sb-running"), null, "inner absolute <a href='/c/...'> overlay MUST NOT receive data-agy-sb-running");

console.log("OK");
`
	cmd := exec.Command("node", "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node subagent beam test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK") {
		t.Fatalf("unexpected output: %s", string(out))
	}
}

func TestClientScriptIncludesOrchestratorExecutorMenu(t *testing.T) {
	h := &Handler{}
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ClientScriptPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("client script status=%d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"__agyPowertoolsOrchestratorLoaded",
		"agy-orch-executor-section",
		"agy-orch-executor-submenu",
		"agy-orch-trigger-label",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("client script missing %q", want)
		}
	}
	if strings.Contains(orchestratorScript, "·") {
		t.Fatalf("orchestrator.js must not contain middle dot separator")
	}
}

func TestMobileManifestEndpoint(t *testing.T) {
	pluginDir := t.TempDir()
	libDir := filepath.Join(pluginDir, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	i18nPath := filepath.Join(libDir, "native-i18n.js")
	if err := os.WriteFile(i18nPath, []byte("window.__i18n=1;"), 0o644); err != nil {
		t.Fatal(err)
	}

	cur := BundleManifestSource{
		CacheKey:   "ck1",
		MainJSETag: `"etag-a"`,
		HTMLHash:   "htmlhash1",
		CSRFToken:  "csrf-1",
	}
	h := &Handler{pluginDir: pluginDir}
	h.WithBundleSource(func(context.Context) BundleManifestSource {
		return cur
	})
	mux := http.NewServeMux()
	h.Register(mux)

	fetch := func() struct {
		SchemaVersion int      `json:"schemaVersion"`
		BundleVersion string   `json:"bundleVersion"`
		CacheKey      string   `json:"cacheKey"`
		MainJSPath    string   `json:"mainJsPath"`
		MainJSETag    string   `json:"mainJsEtag"`
		HTMLHash      string   `json:"htmlHash"`
		CSRFToken     string   `json:"csrfToken"`
		PreloadPaths  []string `json:"preloadPaths"`
	} {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, MobileManifestAPIPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("manifest status = %d body=%s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("manifest Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
		}
		var out struct {
			SchemaVersion int      `json:"schemaVersion"`
			BundleVersion string   `json:"bundleVersion"`
			CacheKey      string   `json:"cacheKey"`
			MainJSPath    string   `json:"mainJsPath"`
			MainJSETag    string   `json:"mainJsEtag"`
			HTMLHash      string   `json:"htmlHash"`
			CSRFToken     string   `json:"csrfToken"`
			PreloadPaths  []string `json:"preloadPaths"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode manifest: %v", err)
		}
		return out
	}

	if IsPublicPath(MobileManifestAPIPath) {
		t.Fatal("mobile manifest must remain behind session auth")
	}

	recPost := httptest.NewRecorder()
	mux.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, MobileManifestAPIPath, nil))
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST manifest status = %d, want 405", recPost.Code)
	}

	m1 := fetch()
	if m1.SchemaVersion != 1 || m1.BundleVersion == "" || m1.MainJSPath != "/main.js?agy=ck1" || m1.CSRFToken != "csrf-1" {
		t.Fatalf("unexpected m1: %+v", m1)
	}
	if len(m1.PreloadPaths) < 7 || m1.PreloadPaths[0] != "/" || m1.PreloadPaths[1] != "/main.js?agy=ck1" {
		t.Fatalf("unexpected preloadPaths: %+v", m1.PreloadPaths)
	}

	// Changing only CSRFToken must NOT change bundleVersion.
	cur.CSRFToken = "csrf-2-rotated"
	m2 := fetch()
	if m2.CSRFToken != "csrf-2-rotated" || m2.BundleVersion != m1.BundleVersion {
		t.Fatalf("CSRF rotation changed bundleVersion: %+v vs %+v", m1, m2)
	}

	// Changing MainJSETag MUST change bundleVersion.
	cur.MainJSETag = `"etag-b"`
	m3 := fetch()
	if m3.BundleVersion == m1.BundleVersion {
		t.Fatalf("expected bundleVersion change when MainJSETag changes: %s", m3.BundleVersion)
	}

	// Changing i18n file MUST change bundleVersion.
	if err := os.WriteFile(i18nPath, []byte("window.__i18n=2222;"), 0o644); err != nil {
		t.Fatal(err)
	}
	m4 := fetch()
	if m4.BundleVersion == m3.BundleVersion {
		t.Fatalf("expected bundleVersion change when i18n.js changes: %s", m4.BundleVersion)
	}
}

func TestPowertoolsAbsorbedFixes(t *testing.T) {
	// 1. Go context endpoint accepts Remote Control rc~ conversation IDs.
	h := &Handler{
		pluginDir:  t.TempDir(),
		appDataDir: t.TempDir(),
		ctxCache:   make(map[string]cachedContext),
	}
	mux := http.NewServeMux()
	h.Register(mux)
	recRC := httptest.NewRecorder()
	mux.ServeHTTP(recRC, httptest.NewRequest(http.MethodGet, ContextAPIPath+"?conversationId=rc~abc123_def", nil))
	if recRC.Code != http.StatusOK || !strings.Contains(recRC.Body.String(), `"available":false`) {
		t.Fatalf("expected rc~ conversationId to pass validation, got %d %s", recRC.Code, recRC.Body.String())
	}

	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not available")
	}

	// 2. JS behavioral tests for rc~ IDs, stale notFullyIdle/zombie suppression,
	//    sidebarProjectLimit retry/resetExpanded, hideLocalMachine, confirmArchive,
	//    and offscreen/blur beam pausing.
	script := `
const vm = require("vm");
const assert = require("assert");
const fs = require("fs");

const effectsSrc = fs.readFileSync("files/effects.js", "utf8");
const clientSrc = fs.readFileSync("files/client.js", "utf8");

let summaries = {};
let liveSnap = null;
let docAttrs = {};
let clickListeners = [];
let appendedBody = [];
let sidebarNav = null;
let timers = [];
let nextTimerId = 1;
let docHidden = false;
let docFocused = true;
let rafCount = 0;
let rafQueue = [];
let blurTimeoutCount = 0;
let ioCallback = null;
const lsData = new Map();

const reduxStore = {
  getState: () => ({ trajectorySummaries: { summaries } }),
  subscribe: () => () => {}
};

function makeFakeEl(tag) {
  return {
    tagName: (tag || "DIV").toUpperCase(),
    id: "",
    textContent: "",
    innerHTML: "",
    style: { setProperty() {} },
    attrs: {},
    isConnected: true,
    parentNode: { removeChild(node) { const idx = appendedBody.indexOf(node); if (idx >= 0) appendedBody.splice(idx, 1); } },
    setAttribute(k, v) { this.attrs[k] = String(v); },
    getAttribute(k) { return this.attrs[k] ?? null; },
    removeAttribute(k) { delete this.attrs[k]; },
    appendChild() {},
    insertBefore() {},
    querySelector() { return null; },
    querySelectorAll() { return []; },
    addEventListener() {},
    getContext: () => ({
      createShader: () => ({}),
      shaderSource() {},
      compileShader() {},
      getShaderParameter: () => true,
      createProgram: () => ({}),
      attachShader() {},
      linkProgram() {},
      getProgramParameter: () => true,
      createBuffer: () => ({}),
      bindBuffer() {},
      bufferData() {},
      getAttribLocation: () => 0,
      enableVertexAttribArray() {},
      vertexAttribPointer() {},
      getUniformLocation: () => ({}),
      viewport() {},
      useProgram() {},
      uniform2f() {},
      uniform1f() {},
      uniform1i() {},
      uniform4fv() {},
      clearColor() {},
      clear() {},
      drawArrays() {},
      deleteBuffer() {},
      deleteProgram() {},
      deleteShader() {},
      getExtension: () => null
    })
  };
}

const composerCard = makeFakeEl("DIV");
composerCard.getBoundingClientRect = () => ({ width: 360, height: 80, top: 400, left: 20, bottom: 480, right: 380 });
composerCard.checkVisibility = () => true;

const ctx = vm.createContext({
  console,
  innerWidth: 400,
  innerHeight: 800,
  devicePixelRatio: 1,
  setTimeout(fn, ms) {
    const id = nextTimerId++;
    if (ms === 50) blurTimeoutCount++;
    timers.push({ id, fn, ms });
    return id;
  },
  clearTimeout(id) { timers = timers.filter(t => t.id !== id); },
  setInterval: () => 0,
  clearInterval: () => {},
  requestAnimationFrame(fn) { rafCount++; rafQueue.push(fn); return rafQueue.length; },
  cancelAnimationFrame: () => { rafQueue = []; },
  ResizeObserver: function () { this.observe = () => {}; this.disconnect = () => {}; },
  IntersectionObserver: function (cb) { ioCallback = cb; this.observe = () => {}; this.disconnect = () => {}; },
  URL,
  URLSearchParams,
  localStorage: { getItem: k => lsData.has(k) ? lsData.get(k) : null, setItem: (k, v) => lsData.set(k, String(v)) },
  location: { pathname: "/c/rc~abc123", href: "https://example.test/c/rc~abc123", origin: "https://example.test" },
  navigator: { userAgent: "Mozilla/5.0" },
  matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
  getComputedStyle: () => ({ position: "relative", borderRadius: "16px", backgroundColor: "rgb(20,20,20)", color: "rgb(66,133,244)" }),
  fetch: () => Promise.resolve({ ok: false, json: () => Promise.resolve({}) }),
  document: {
    readyState: "loading",
    get hidden() { return docHidden; },
    hasFocus: () => docFocused,
    documentElement: {
      clientWidth: 400,
      clientHeight: 800,
      classList: { contains: () => true },
      setAttribute(k, v) { docAttrs[k] = String(v); },
      removeAttribute(k) { delete docAttrs[k]; },
      style: { setProperty() {} }
    },
    body: {
      classList: { contains: () => true },
      appendChild(el) { appendedBody.push(el); },
      removeChild(el) { const idx = appendedBody.indexOf(el); if (idx >= 0) appendedBody.splice(idx, 1); }
    },
    head: { appendChild() {} },
    getElementById: () => null,
    querySelector: (sel) => {
      if (sel === '[role="navigation"][aria-label="Sidebar"]' || sel === '[role="navigation"][data-agy-original-aria-label="Sidebar"]') return sidebarNav;
      return null;
    },
    querySelectorAll: (sel) => {
      if (sel === ".surface-composer-card") return [composerCard];
      return [];
    },
    createElement: makeFakeEl,
    addEventListener(ev, fn, cap) { if (ev === "click") clickListeners.push({ fn, cap: Boolean(cap) }); }
  },
  addEventListener() {}
});
ctx.window = ctx;
ctx.globalThis = ctx;
ctx.__agyFiber = {
  fiber: el => el && el.__rf || null,
  store: () => reduxStore,
  agentState: () => liveSnap ? { provider: { getState: () => liveSnap, subscribe: () => () => {} }, state: liveSnap } : null
};

vm.runInContext(effectsSrc, ctx);
vm.runInContext(clientSrc, ctx);

const api = ctx.__agyPowertoolsExec;

// A. rc~ and composite conversation IDs
assert.strictEqual(api.extractConversationIdFromPath("/c/rc~abc123"), "rc~abc123");
assert.strictEqual(api.extractConversationIdFromPath("/c/rc~abc123+other-1"), "rc~abc123");
assert.strictEqual(api.extractConversationIdFromPath("/c/rc~abc123+other-1", false), "");
assert.strictEqual(api.extractConversationIdFromPath("/c/..%2Fescape"), "");

// B. Stale notFullyIdle suppressed after completed real subagent + response-only plannerResponse (#792)
summaries = {
  "main-1": { status: 1, notFullyIdle: true, latestExecutorTerminationReason: 4 },
  "sub-done": { parentConversationId: "main-1", nestingDepth: 1, status: 1, terminationReason: 2 }
};
liveSnap = {
  conversationId: "main-1",
  status: 1,
  executorMetadata: { terminationReason: 0 },
  turns: [{ startStepIndex: 10 }],
  trajectorySlice: {
    stepsInSlice: [
      { status: 3, metadata: { sourceTrajectoryStepInfo: { stepIndex: 10 } }, step: { case: "plannerResponse", value: { response: "All done.", toolCalls: [] } } }
    ]
  }
};
assert.strictEqual(api.evalComposerRunning("main-1"), false, "stale notFullyIdle after completed subagent + final response must NOT light beam");

// C. Zombie child carrying only stale notFullyIdle under terminally idle parent is suppressed (#792)
summaries = {
  "main-term": { status: 1, terminationReason: 2 },
  "sub-zombie": { parentConversationId: "main-term", nestingDepth: 1, status: 1, notFullyIdle: true, terminationReason: 4 }
};
liveSnap = { conversationId: "main-term", status: 1, executorMetadata: { terminationReason: 2 } };
assert.strictEqual(api.evalComposerRunning("main-term"), false, "zombie child under terminal parent must NOT light beam");
assert.strictEqual(api.runningSidebarStatus("main-term"), "", "zombie child under terminal parent must NOT light sidebar");

// D. sidebarProjectLimit late-mount retry + resetExpanded (#804 / #674)
let dispatchedState = null;
const makeSidebarNode = () => ({
  __rf: {
    memoizedState: {
      memoizedState: { onlyShowFirstFewConvos: { g1: false }, other: 1 },
      queue: {
        dispatch(fn) { dispatchedState = fn({ onlyShowFirstFewConvos: { g1: false }, other: 1 }); }
      }
    }
  }
});
sidebarNav = null;
timers = [];
api.applySidebarProjectLimit(3, true);
assert.strictEqual(dispatchedState, null, "before sidebar mounts no dispatch occurs");
assert.ok(timers.some(t => t.ms === 120), "late-mount retry timer must be scheduled");
sidebarNav = makeSidebarNode();
const retryTimer = timers.find(t => t.ms === 120);
retryTimer.fn();
assert.ok(dispatchedState, "retry must dispatch once sidebar mounts");
api.applySidebarProjectLimit(5, true);
assert.strictEqual(JSON.stringify(dispatchedState.onlyShowFirstFewConvos), "{}", "changing limit must reset expanded groups");

// E. hideLocalMachine toggle
api.applyHideLocalMachine(true);
assert.strictEqual(docAttrs["data-agy-hide-local-machine"], "1");
api.applyHideLocalMachine(false);
assert.strictEqual(docAttrs["data-agy-hide-local-machine"], undefined);

// F. confirmArchive toggle intercepts archive click and allows confirmed re-click
api.applyConfirmArchive(true);
let archiveClicked = 0;
const archiveItem = {
  isConnected: true,
  closest: sel => sel === '[data-testid="conversation-archive-menu-item"]' ? archiveItem : null,
  click() {
    archiveClicked++;
    for (const l of clickListeners) l.fn({ target: archiveItem, preventDefault() {}, stopPropagation() {}, stopImmediatePropagation() {} });
  }
};
let prevented = false;
for (const l of clickListeners) {
  l.fn({ target: archiveItem, preventDefault() { prevented = true; }, stopPropagation() {}, stopImmediatePropagation() {} });
}
assert.strictEqual(prevented, true, "archive click must be intercepted when confirmArchive is on");
assert.strictEqual(appendedBody.length, 1, "confirm dialog must be mounted");
assert.strictEqual(archiveClicked, 0, "original archive click must not fire before confirmation");

// G. effects.js offscreen pause & unfocused throttle (#625)
rafCount = 0;
rafQueue = [];
blurTimeoutCount = 0;
ctx.__agyPowertoolsEffects.setBeamPreview(true);
assert.strictEqual(rafCount, 1, "visible focused beam schedules RAF");
docFocused = false;
rafCount = 0;
blurTimeoutCount = 0;
// Drain one focused frame -> next scheduling while unfocused must use 50ms blur timer
const firstRaf = rafQueue.shift();
firstRaf(16);
assert.strictEqual(rafCount, 0, "unfocused visible beam must NOT immediately schedule RAF");
assert.ok(blurTimeoutCount >= 1, "unfocused visible beam must throttle via 50ms timer");
composerCard.checkVisibility = () => false;
if (ioCallback) ioCallback([{ isIntersecting: false }]);
timers = [];
rafCount = 0;
blurTimeoutCount = 0;
ctx.__agyPowertoolsEffects.sync();
assert.strictEqual(rafCount, 0, "offscreen beam must NOT schedule RAF");
assert.strictEqual(blurTimeoutCount, 0, "offscreen beam must NOT schedule blur timer");

// H. Single-tilde strikethrough fix (#618)
const spans = api.scanMarkdownDelSpans("range ~10~ and ~~deleted~~ and \x60~code~\x60");
assert.strictEqual(spans.length, 2, "must detect single and double tilde spans while ignoring inline code");
assert.strictEqual(spans[0].kind, "single");
assert.strictEqual(spans[0].text, "10");
assert.strictEqual(spans[1].kind, "double");
assert.strictEqual(spans[1].text, "deleted");

const singleDel = makeFakeEl("DEL");
singleDel.textContent = "10";
singleDel.closest = sel => sel === "[data-markdown-root]" ? mdRoot : null;
const doubleDel = makeFakeEl("DEL");
doubleDel.textContent = "deleted";
doubleDel.closest = sel => sel === "[data-markdown-root]" ? mdRoot : null;
const mdRoot = makeFakeEl("DIV");
mdRoot.__rf = { memoizedProps: { markdown: "range ~10~ and ~~deleted~~" } };
mdRoot.querySelectorAll = sel => sel === "del" ? [singleDel, doubleDel] : [];
const prevQSA = ctx.document.querySelectorAll;
ctx.document.querySelectorAll = sel => {
  if (sel === "[data-markdown-root] del") return [singleDel, doubleDel];
  return prevQSA(sel);
};
api.fixSingleTildeInScope(ctx.document);
assert.strictEqual(singleDel.getAttribute("data-agy-single-tilde"), "1", "single-tilde del must be marked");
assert.strictEqual(doubleDel.getAttribute("data-agy-single-tilde"), null, "double-tilde del must stay strikethrough");

// I. Pinned chat subtitle project name (#712)
summaries = {
  "pin-1": { annotations: { pinned: true }, projectId: "proj-1", trajectoryMetadata: { projectId: "proj-1" } },
  "pin-2": { annotations: { pinned: false }, projectId: "proj-1", trajectoryMetadata: { projectId: "proj-1" } }
};
const origGetState = reduxStore.getState;
reduxStore.getState = () => ({
  trajectorySummaries: { summaries },
  projects: { projects: [{ id: "proj-1", name: "MyApp" }] }
});
const pinSub = makeFakeEl("SPAN");
pinSub.textContent = "Branch main";
const pinRow = makeFakeEl("DIV");
pinRow.setAttribute("data-testid", "conversation-row-sidebar");
pinRow.setAttribute("data-cascade-id", "pin-1");
pinRow.closest = () => null;
pinRow.querySelectorAll = () => [pinSub];
const unpinSub = makeFakeEl("SPAN");
unpinSub.textContent = "Branch dev";
const unpinRow = makeFakeEl("DIV");
unpinRow.setAttribute("data-testid", "conversation-row-sidebar");
unpinRow.setAttribute("data-cascade-id", "pin-2");
unpinRow.closest = () => null;
unpinRow.querySelectorAll = () => [unpinSub];
ctx.document.querySelectorAll = sel => {
  if (sel === '[data-testid="conversation-row-sidebar"][data-cascade-id]') return [pinRow, unpinRow];
  if (sel === "[data-agy-pinned-project]") return [pinSub].filter(el => el.getAttribute("data-agy-pinned-project"));
  return prevQSA(sel);
};
api.applyPinnedProject(true);
assert.strictEqual(pinSub.getAttribute("data-agy-pinned-project"), "MyApp", "pinned row subtitle must get project prefix");
assert.strictEqual(unpinSub.getAttribute("data-agy-pinned-project"), null, "unpinned row subtitle must NOT get prefix");
api.applyPinnedProject(false);
assert.strictEqual(pinSub.getAttribute("data-agy-pinned-project"), null, "disabling must clear project prefix");
reduxStore.getState = origGetState;

// J. Center conversation with open right Overview panel (#760)
const hostProps = new Map();
const ovGutter = makeFakeEl("DIV");
ovGutter.setAttribute("data-testid", "overview-panel-host-gutter");
ovGutter.hasAttribute = k => Object.prototype.hasOwnProperty.call(ovGutter.attrs, k);
ovGutter.getBoundingClientRect = () => ({ width: 320, left: 880, right: 1200 });
const ovHost = makeFakeEl("DIV");
ovHost.children = [ovGutter];
ovHost.style = {
  setProperty(k, v) { hostProps.set(k, v); },
  removeProperty(k) { hostProps.delete(k); }
};
ovHost.getBoundingClientRect = () => ({ width: 1200, left: 0, right: 1200 });
ctx.document.querySelectorAll = sel => {
  if (sel === '[data-testid="overview-panel-host"]') return [ovHost];
  return prevQSA(sel);
};
api.applyCenterConversation(true);
assert.strictEqual(docAttrs["data-agy-center-conversation"], "1");
assert.strictEqual(hostProps.get("--agy-overview-gutter-reserve"), "320px");
ovGutter.setAttribute("data-ending-style", "");
api.syncOverviewGutterReserves();
assert.strictEqual(hostProps.has("--agy-overview-gutter-reserve"), false, "ending gutter must clear reserve");
ovGutter.removeAttribute("data-ending-style");
api.syncOverviewGutterReserves();
assert.strictEqual(hostProps.get("--agy-overview-gutter-reserve"), "320px");
api.applyCenterConversation(false);
assert.strictEqual(docAttrs["data-agy-center-conversation"], undefined);
assert.strictEqual(hostProps.has("--agy-overview-gutter-reserve"), false, "disabling must clear reserve");

console.log("OK");
`
	cmd := exec.Command("node", "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node absorbed fixes test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK") {
		t.Fatalf("unexpected output: %s", string(out))
	}
}
