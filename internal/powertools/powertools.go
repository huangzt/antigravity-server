// Package powertools brings lightweight Chinese localization, compact chat
// layout, live 5h/weekly quota display, multi-account quota overview, and
// safe account switching to the remote web UI by pairing language_server's
// native quota RPCs with a locally installed agy-powertools plugin (when present).
package powertools

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AFSlayer/antigravity-server/internal/auth"
	"github.com/AFSlayer/antigravity-server/internal/config"
	"github.com/AFSlayer/antigravity-server/internal/customplugins"
	"github.com/AFSlayer/antigravity-server/internal/lsproc"
	"github.com/AFSlayer/antigravity-server/internal/webpush"
)

const (
	ClientScriptPath      = "/__agy/powertools/client.js"
	I18nScriptPath        = "/__agy/powertools/i18n.js"
	ZhTWScriptPath        = "/__agy/powertools/zh-tw.js"
	OverviewAPIPath       = "/__agy/api/powertools/overview"
	ContextAPIPath        = "/__agy/api/powertools/context"
	LocaleAPIPath         = "/__agy/api/powertools/locale"
	ProjectsAPIPath       = "/__agy/api/powertools/projects"
	NetworkAPIPath        = "/__agy/api/powertools/network"
	PingAPIPath           = "/__agy/api/powertools/ping"
	HandoffAPIPath        = "/__agy/api/powertools/handoff"
	HandoffRedeemPath     = "/__agy/handoff"
	RefreshQuotaPath      = "/__agy/api/powertools/refresh-quotas"
	SwitchAccountPath     = "/__agy/api/powertools/switch-account"
	MobileManifestAPIPath = "/__agy/api/mobile/manifest"
	nodeBridgeTimeout     = 45 * time.Second
	contextBridgeLimit    = 10 * time.Second
	contextCacheTTL       = 2 * time.Second
	projectsCacheTTL      = 15 * time.Second
	handoffTTL            = 45 * time.Second
	maxHandoffTokens      = 64
)

// IsPublicPath reports whether path should bypass session auth (the CORS ping
// probe and single-use handoff redemption endpoint).
func IsPublicPath(path string) bool {
	return path == PingAPIPath || path == HandoffRedeemPath
}

//go:embed files/effects.js
var effectsScript string

//go:embed files/client.js
var clientScript string

//go:embed files/orchestrator.js
var orchestratorScript string

var clientVersion = func() string {
	sum := sha256.Sum256([]byte(effectsScript + "\n" + clientScript + "\n" + orchestratorScript))
	return hex.EncodeToString(sum[:6])
}()

// ClientScriptURL is the versioned script path injected into the web UI.
var ClientScriptURL = ClientScriptPath + "?v=" + clientVersion

var validAccountIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
var validConvIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_~-]{0,127}$`)

var (
	tierUltraRe         = regexp.MustCompile(`(?i)ultra`)
	tierProRe           = regexp.MustCompile(`(?i)\bpro\b`)
	tierPlusRe          = regexp.MustCompile(`(?i)plus`)
	tierTeamRe          = regexp.MustCompile(`(?i)team|business|enterprise`)
	tierFreeRe          = regexp.MustCompile(`(?i)free|standard|default`)
	tierExplicitMultRe  = regexp.MustCompile(`(?i)(?:\bultra[\s_-]*|\b)(\d+)\s*[x×](?:$|[\W_])`)
	tierBestPlanTextRe  = regexp.MustCompile(`(?i)\bsubscribed\s+to\s+the\s+best\s+google\s+ai\s+plan\b`)
	tierUltraLiteRe     = regexp.MustCompile(`(?i)ultra[\s_-]*lite`)
	tierUpgradeHigherRe = regexp.MustCompile(`(?is)\bupgrade\b.*\b(?:higher\s+google\s+ai\s+ultra|highest\s+rate\s+limits)\b`)
)

var supportedPackLangs = map[string]bool{
	"fr":    true,
	"ja":    true,
	"ko":    true,
	"de":    true,
	"es":    true,
	"ru":    true,
	"vi":    true,
	"pt-BR": true,
	"tr":    true,
	"th":    true,
}

var supportedAllLangs = map[string]bool{
	"zh-CN": true,
	"zh-TW": true,
	"en":    true,
	"fr":    true,
	"ja":    true,
	"ko":    true,
	"de":    true,
	"es":    true,
	"ru":    true,
	"vi":    true,
	"pt-BR": true,
	"tr":    true,
	"th":    true,
}

// QuotaBucket is one 5h or weekly remaining-quota bucket.
type QuotaBucket struct {
	BucketID          string   `json:"bucketId"`
	Window            string   `json:"window"` // "5h" or "weekly"
	RemainingFraction *float64 `json:"remainingFraction"`
	ResetTimeMs       *int64   `json:"resetTimeMs,omitempty"`
	Description       string   `json:"description,omitempty"`
}

// QuotaGroup is a model family quota group (e.g. Gemini Models, Claude and GPT models).
type QuotaGroup struct {
	DisplayName string        `json:"displayName"`
	Buckets     []QuotaBucket `json:"buckets"`
}

type tierInfo struct {
	ID                      string `json:"id,omitempty"`
	Name                    string `json:"name,omitempty"`
	Description             string `json:"description,omitempty"`
	UpgradeSubscriptionText string `json:"upgradeSubscriptionText,omitempty"`
	UpgradeSubscriptionURI  string `json:"upgradeSubscriptionUri,omitempty"`
	Multiplier              int    `json:"multiplier,omitempty"`
}

type subscriptionIdentity struct {
	Family     string
	Multiplier int
	Style      string
	Label      string
	ShortLabel string
}

func resolveSubscriptionIdentity(t tierInfo) subscriptionIdentity {
	name := strings.TrimSpace(t.Name)
	id := strings.TrimSpace(t.ID)
	desc := strings.TrimSpace(t.Description)
	values := strings.TrimSpace(strings.Join([]string{name, id, desc}, " "))

	family := "unknown"
	switch {
	case tierUltraRe.MatchString(values):
		family = "ultra"
	case tierProRe.MatchString(values):
		family = "pro"
	case tierPlusRe.MatchString(values):
		family = "plus"
	case tierTeamRe.MatchString(values):
		family = "team"
	case tierFreeRe.MatchString(values):
		family = "free"
	}

	multiplier := 0
	if family == "ultra" {
		if t.Multiplier > 1 && t.Multiplier <= 1000 {
			multiplier = t.Multiplier
		} else if m := tierExplicitMultRe.FindStringSubmatch(values); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 1 && n <= 1000 {
				multiplier = n
			}
		}
		if multiplier == 0 {
			upgradeText := strings.TrimSpace(t.UpgradeSubscriptionText)
			upgradeURI := strings.TrimSpace(t.UpgradeSubscriptionURI)
			switch {
			case tierBestPlanTextRe.MatchString(upgradeText):
				multiplier = 20
			case tierUltraLiteRe.MatchString(values) || tierUpgradeHigherRe.MatchString(upgradeText) || upgradeURI != "":
				multiplier = 5
			}
		}
	}

	style := family
	if family == "ultra" && multiplier > 0 {
		style = fmt.Sprintf("ultra%d", multiplier)
	}

	label := name
	if family == "ultra" && multiplier > 0 {
		label = fmt.Sprintf("Google AI Ultra %dx", multiplier)
	}

	shortLabel := name
	switch family {
	case "ultra":
		if multiplier > 0 {
			shortLabel = fmt.Sprintf("Ultra %dx", multiplier)
		} else {
			shortLabel = "Ultra"
		}
	case "pro":
		shortLabel = "Pro"
	case "plus":
		shortLabel = "Plus"
	case "team":
		shortLabel = "Team"
	case "free":
		shortLabel = "Free"
	}

	return subscriptionIdentity{
		Family:     family,
		Multiplier: multiplier,
		Style:      style,
		Label:      label,
		ShortLabel: shortLabel,
	}
}

func mergeTierInfo(existing, incoming tierInfo) tierInfo {
	hasExisting := strings.TrimSpace(existing.ID) != "" || strings.TrimSpace(existing.Name) != ""
	hasIncoming := strings.TrimSpace(incoming.ID) != "" || strings.TrimSpace(incoming.Name) != ""
	if !hasIncoming {
		return existing
	}
	if !hasExisting {
		return incoming
	}
	sameIdentity := (existing.ID == "" || incoming.ID == "" || existing.ID == incoming.ID) &&
		(existing.Name == "" || incoming.Name == "" || existing.Name == incoming.Name) &&
		(existing.ID == incoming.ID || existing.Name == incoming.Name)
	if !sameIdentity {
		return incoming
	}
	merged := incoming
	if merged.ID == "" {
		merged.ID = existing.ID
	}
	if merged.Name == "" {
		merged.Name = existing.Name
	}
	if merged.Description == "" {
		merged.Description = existing.Description
	}
	hasIncomingEnrichment := strings.TrimSpace(incoming.UpgradeSubscriptionText) != "" ||
		strings.TrimSpace(incoming.UpgradeSubscriptionURI) != "" ||
		incoming.Multiplier > 1
	if !hasIncomingEnrichment {
		if existing.UpgradeSubscriptionText != "" {
			merged.UpgradeSubscriptionText = existing.UpgradeSubscriptionText
		}
		if existing.UpgradeSubscriptionURI != "" {
			merged.UpgradeSubscriptionURI = existing.UpgradeSubscriptionURI
		}
		if existing.Multiplier > 1 {
			merged.Multiplier = existing.Multiplier
		}
	}
	return merged
}

// AccountView is the sanitized public summary of one account (never contains secrets/hashes).
type AccountView struct {
	ID             string       `json:"id"`
	Email          string       `json:"email"`
	Name           string       `json:"name,omitempty"`
	Alias          string       `json:"alias,omitempty"`
	TierName       string       `json:"tierName,omitempty"`
	TierShort      string       `json:"tierShort,omitempty"`
	TierStyle      string       `json:"tierStyle,omitempty"`
	TierMultiplier int          `json:"tierMultiplier,omitempty"`
	Active         bool         `json:"active"`
	Disabled       bool         `json:"disabled,omitempty"`
	HasCredential  bool         `json:"hasCredential"`
	Quarantined    bool         `json:"quarantined,omitempty"`
	LastUsedAtMs   int64        `json:"lastUsedAtMs,omitempty"`
	Groups         []QuotaGroup `json:"groups"`
	rawTier        tierInfo
}

// OverviewResponse is returned by GET /__agy/api/powertools/overview.
type OverviewResponse struct {
	CurrentEmail          string        `json:"currentEmail,omitempty"`
	CurrentName           string        `json:"currentName,omitempty"`
	CurrentPlan           string        `json:"currentPlan,omitempty"`
	CurrentPlanShort      string        `json:"currentPlanShort,omitempty"`
	CurrentPlanStyle      string        `json:"currentPlanStyle,omitempty"`
	CurrentPlanMultiplier int           `json:"currentPlanMultiplier,omitempty"`
	LiveGroups            []QuotaGroup  `json:"liveGroups"`
	Accounts              []AccountView `json:"accounts"`
	CanSwitch             bool          `json:"canSwitch"`
	HasI18n               bool          `json:"hasI18n"`
	HideClaudeQuota       bool          `json:"hideClaudeQuota,omitempty"`
	SidebarProjectLimit   int           `json:"sidebarProjectLimit,omitempty"`
	FetchedAtMs           int64         `json:"fetchedAtMs"`
}

// ProjectPathView is one Antigravity project with its decoded local folder path.
type ProjectPathView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URI  string `json:"uri,omitempty"`
	Path string `json:"path"`
}

type cachedContext struct {
	fetchedAt  time.Time
	transcript int64
	payload    map[string]any
}

type cachedLocale struct {
	mtime int64
	raw   []byte
}

// NetworkEndpoint describes one reachable host address (LAN IP or public URL).
type NetworkEndpoint struct {
	URL   string `json:"url"`
	IP    string `json:"ip,omitempty"`
	Iface string `json:"iface,omitempty"`
	Kind  string `json:"kind"` // "public" | "lan" | "vpn"
}

type handoffEntry struct {
	expiresAt time.Time
	nextPath  string
}

// BundleManifestSource supplies the upstream bundle identifiers and current
// CSRF token surfaced by GET /__agy/api/mobile/manifest.
type BundleManifestSource struct {
	CacheKey   string
	MainJSETag string
	HTMLHash   string
	CSRFToken  string
}

// Handler serves the powertools mobile UI assets and quota/account APIs.
type Handler struct {
	instance       *lsproc.Instance
	pluginDir      string
	dataDir        string
	appDataDir     string
	trusted        []*net.IPNet
	publicURL      string
	lanURL         string
	listenPort     int
	sessionStarter func(http.ResponseWriter, *http.Request) error
	bundleSource   func(context.Context) BundleManifestSource
	opMu           sync.Mutex // serializes refresh/switch Node calls
	ctxMu          sync.Mutex
	ctxCache       map[string]cachedContext
	localeMu       sync.Mutex
	localeCache    map[string]cachedLocale
	projectsMu     sync.Mutex
	projectsAt     time.Time
	projectsCache  []ProjectPathView
	handoffMu      sync.Mutex
	handoffs       map[string]handoffEntry
}

// NewHandler builds a powertools handler targeting instance and auto-discovering
// the local agy-powertools installation (if present).
func NewHandler(instance *lsproc.Instance) *Handler {
	geminiDir := config.GeminiDir()
	pluginDir := strings.TrimSpace(os.Getenv("AGY_POWERTOOLS_DIR"))
	if pluginDir == "" {
		pluginDir = filepath.Join(geminiDir, "config", "plugins", "agy-powertools")
	}
	appDataDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR"))
	if appDataDir == "" {
		appDataDir = filepath.Join(geminiDir, "antigravity")
	}
	dataDir := filepath.Join(appDataDir, "plugin_data", "agy-powertools")
	return &Handler{
		instance:    instance,
		pluginDir:   pluginDir,
		dataDir:     dataDir,
		appDataDir:  appDataDir,
		listenPort:  8765,
		ctxCache:    make(map[string]cachedContext),
		localeCache: make(map[string]cachedLocale),
		handoffs:    make(map[string]handoffEntry),
	}
}

// WithSameOrigin configures same-origin verification for POST API routes.
func (h *Handler) WithSameOrigin(trusted []*net.IPNet, publicURL string) *Handler {
	h.trusted = trusted
	h.publicURL = publicURL
	return h
}

// WithListenPort sets the local HTTP listen port used when building LAN URLs.
func (h *Handler) WithListenPort(port int) *Handler {
	if port > 0 {
		h.listenPort = port
	}
	return h
}

// WithLANURL configures an explicit preferred LAN URL (for example an HTTPS
// split-DNS LAN domain like https://lan.ydlims.net:8443) advertised ahead of
// auto-discovered plaintext LAN IPs.
func (h *Handler) WithLANURL(raw string) *Handler {
	h.lanURL = strings.TrimRight(strings.TrimSpace(raw), "/")
	return h
}

// WithSessionStarter wires Authenticator.StartSession for seamless single-use
// cross-origin network handoff without re-typing the password.
func (h *Handler) WithSessionStarter(fn func(http.ResponseWriter, *http.Request) error) *Handler {
	h.sessionStarter = fn
	return h
}

// WithBundleSource wires the proxy's patched bundle snapshot into the
// authenticated mobile offline cache manifest endpoint.
func (h *Handler) WithBundleSource(fn func(context.Context) BundleManifestSource) *Handler {
	h.bundleSource = fn
	return h
}

// Register mounts powertools routes on mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc(ClientScriptPath, h.handleClientScript)
	mux.HandleFunc(I18nScriptPath, h.handleI18nScript)
	mux.HandleFunc(ZhTWScriptPath, h.handleZhTWScript)
	mux.HandleFunc(OverviewAPIPath, h.handleOverview)
	mux.HandleFunc(ContextAPIPath, h.handleContext)
	mux.HandleFunc(LocaleAPIPath, h.handleLocalePack)
	mux.HandleFunc(ProjectsAPIPath, h.handleProjects)
	mux.HandleFunc(NetworkAPIPath, h.handleNetwork)
	mux.HandleFunc(PingAPIPath, h.handlePing)
	mux.HandleFunc(HandoffAPIPath, h.handleCreateHandoff)
	mux.HandleFunc(HandoffRedeemPath, h.handleRedeemHandoff)
	mux.HandleFunc(RefreshQuotaPath, h.handleRefreshQuotas)
	mux.HandleFunc(SwitchAccountPath, h.handleSwitchAccount)
	mux.HandleFunc(MobileManifestAPIPath, h.handleMobileManifest)
}

func (h *Handler) checkSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if ok, _ := auth.CheckSameOrigin(r, h.trusted, h.publicURL); ok {
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]any{"error": "请求来源校验未通过"})
	return false
}

func (h *Handler) i18nFilePath() string {
	return filepath.Join(h.pluginDir, "lib", "native-i18n.js")
}

func (h *Handler) hasI18n() bool {
	st, err := os.Stat(h.i18nFilePath())
	return err == nil && !st.IsDir()
}

func (h *Handler) canRunNodeBridge() bool {
	if _, err := os.Stat(filepath.Join(h.pluginDir, "lib", "accounts.mjs")); err != nil {
		return false
	}
	_, err := exec.LookPath("node")
	return err == nil
}

func (h *Handler) canRunContextParser() bool {
	if _, err := os.Stat(filepath.Join(h.pluginDir, "lib", "session-parser.mjs")); err != nil {
		return false
	}
	_, err := exec.LookPath("node")
	return err == nil
}

func (h *Handler) handleClientScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, effectsScript)
		_, _ = io.WriteString(w, "\n")
		_, _ = io.WriteString(w, clientScript)
		_, _ = io.WriteString(w, "\n")
		_, _ = io.WriteString(w, orchestratorScript)
	}
}

func (h *Handler) handleI18nScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-cache")
	data, err := os.ReadFile(h.i18nFilePath())
	if err != nil {
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "/* agy-powertools native-i18n.js not installed */\n")
		}
		return
	}
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

func (h *Handler) handleZhTWScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-cache")
	data, err := os.ReadFile(filepath.Join(h.pluginDir, "lib", "zh-tw.mjs"))
	if err != nil {
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "/* agy-powertools zh-tw.mjs not installed */\n")
		}
		return
	}
	// Convert ESM `export function toZhTw` into a browser-safe IIFE exposing globalThis.__agyToZhTw.
	body := strings.Replace(string(data), "export function toZhTw", "function toZhTw", 1)
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, "(() => {\n"+body+"\nif (typeof toZhTw === 'function') globalThis.__agyToZhTw = toZhTw;\n})();\n")
	}
}

func (h *Handler) handleLocalePack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	lang := strings.TrimSpace(r.URL.Query().Get("lang"))
	if !supportedAllLangs[lang] {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Unsupported language"})
		return
	}
	if !supportedPackLangs[lang] {
		writeJSON(w, http.StatusOK, map[string]any{"lang": lang, "available": true, "pack": nil})
		return
	}

	indexPath := filepath.Join(h.pluginDir, "lib", "locales", "index.mjs")
	indexStat, err := os.Stat(indexPath)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"lang": lang, "available": false, "pack": nil})
		return
	}
	curMtime := indexStat.ModTime().UnixNano()
	if langStat, lerr := os.Stat(filepath.Join(h.pluginDir, "lib", "locales", lang+".mjs")); lerr == nil {
		if lm := langStat.ModTime().UnixNano(); lm > curMtime {
			curMtime = lm
		}
	}

	h.localeMu.Lock()
	if cached, ok := h.localeCache[lang]; ok && cached.mtime == curMtime {
		h.localeMu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached.raw)
		return
	}
	h.localeMu.Unlock()

	if _, err := exec.LookPath("node"); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"lang": lang, "available": false, "pack": nil})
		return
	}

	raw, err := h.loadLocalePackJSON(r.Context(), lang)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"lang": lang, "available": false, "pack": nil})
		return
	}

	h.localeMu.Lock()
	if h.localeCache == nil {
		h.localeCache = make(map[string]cachedLocale)
	}
	h.localeCache[lang] = cachedLocale{mtime: curMtime, raw: raw}
	h.localeMu.Unlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (h *Handler) loadLocalePackJSON(ctx context.Context, lang string) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, contextBridgeLimit)
	defer cancel()

	const script = `
import { pathToFileURL } from 'node:url';
import { join } from 'node:path';

const pluginDir = process.env.AGY_PT_PLUGIN_DIR;
const lang = process.argv[1];
const { getLocalePack } = await import(pathToFileURL(join(pluginDir, 'lib', 'locales', 'index.mjs')).href);
const pack = getLocalePack(lang);
console.log(JSON.stringify({ lang, available: Boolean(pack), pack: pack || null }));
`
	cmd := exec.CommandContext(cctx, "node", "--input-type=module", "-e", script, lang)
	cmd.Env = append(os.Environ(), "AGY_PT_PLUGIN_DIR="+h.pluginDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "{") {
			return []byte(line), nil
		}
	}
	return nil, errors.New("empty locale pack output")
}

func (h *Handler) handleNetwork(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	port := h.listenPort
	if port <= 0 {
		port = 8765
	}
	endpoints := make([]NetworkEndpoint, 0, 5)
	if h.lanURL != "" {
		iface := "LAN"
		if strings.HasPrefix(strings.ToLower(h.lanURL), "https://") {
			iface = "HTTPS"
		}
		endpoints = append(endpoints, NetworkEndpoint{URL: h.lanURL, Kind: "lan", Iface: iface})
	}
	if pub := strings.TrimRight(strings.TrimSpace(h.publicURL), "/"); pub != "" {
		endpoints = append(endpoints, NetworkEndpoint{URL: pub, Kind: "public"})
	}
	for _, lan := range discoverLANEndpoints(port) {
		endpoints = append(endpoints, lan)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"publicUrl":   strings.TrimRight(strings.TrimSpace(h.publicURL), "/"),
		"listenPort":  port,
		"endpoints":   endpoints,
		"hasHandoff":  h.sessionStarter != nil,
		"fetchedAtMs": time.Now().UnixMilli(),
	})
}

func (h *Handler) handlePing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Private-Network", "true")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, `{"ok":true}`)
	}
}

func sanitizeRelativeNext(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "\r\n\\") {
		return "/"
	}
	return s
}

func (h *Handler) handleCreateHandoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	if h.sessionStarter == nil {
		writeJSON(w, http.StatusOK, map[string]any{"token": ""})
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 2048))
	var req struct {
		Next string `json:"next"`
	}
	_ = json.Unmarshal(body, &req)
	nextPath := sanitizeRelativeNext(req.Next)

	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to create handoff token"})
		return
	}
	tok := base64.RawURLEncoding.EncodeToString(buf)

	h.handoffMu.Lock()
	if h.handoffs == nil {
		h.handoffs = make(map[string]handoffEntry)
	}
	now := time.Now()
	for k, v := range h.handoffs {
		if now.After(v.expiresAt) {
			delete(h.handoffs, k)
		}
	}
	if len(h.handoffs) >= maxHandoffTokens {
		h.handoffs = make(map[string]handoffEntry)
	}
	h.handoffs[tok] = handoffEntry{expiresAt: now.Add(handoffTTL), nextPath: nextPath}
	h.handoffMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"token": tok,
		"next":  nextPath,
	})
}

func (h *Handler) handleRedeemHandoff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")

	tok := strings.TrimSpace(r.URL.Query().Get("t"))
	fallbackNext := sanitizeRelativeNext(r.URL.Query().Get("next"))
	if tok == "" || h.sessionStarter == nil {
		http.Redirect(w, r, fallbackNext, http.StatusFound)
		return
	}

	h.handoffMu.Lock()
	entry, ok := h.handoffs[tok]
	delete(h.handoffs, tok)
	h.handoffMu.Unlock()

	if !ok || time.Now().After(entry.expiresAt) {
		http.Redirect(w, r, fallbackNext, http.StatusFound)
		return
	}
	if err := h.sessionStarter(w, r); err != nil {
		http.Redirect(w, r, fallbackNext, http.StatusFound)
		return
	}
	dest := entry.nextPath
	if dest == "" {
		dest = fallbackNext
	}
	http.Redirect(w, r, dest, http.StatusFound)
}

func discoverLANEndpoints(port int) []NetworkEndpoint {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []NetworkEndpoint
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.HasPrefix(name, "lo") || strings.HasPrefix(name, "awdl") || strings.HasPrefix(name, "llw") ||
			strings.HasPrefix(name, "anpi") || strings.HasPrefix(name, "bridge") || strings.HasPrefix(name, "docker") ||
			strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "virbr") || strings.HasPrefix(name, "vmnet") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsLinkLocalMulticast() {
				continue
			}
			ipStr := ip4.String()
			if seen[ipStr] {
				continue
			}
			kind := ""
			if strings.HasPrefix(name, "utun") || strings.HasPrefix(name, "tun") || strings.HasPrefix(name, "wg") || strings.HasPrefix(name, "tailscale") {
				if isPrivateRFC1918(ip4) || isCGNAT(ip4) {
					kind = "vpn"
				} else {
					continue
				}
			} else if isPrivateRFC1918(ip4) {
				kind = "lan"
			} else if isCGNAT(ip4) {
				kind = "vpn"
			} else {
				continue
			}
			seen[ipStr] = true
			out = append(out, NetworkEndpoint{
				URL:   fmt.Sprintf("http://%s:%d", ipStr, port),
				IP:    ipStr,
				Iface: iface.Name,
				Kind:  kind,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "lan"
		}
		return out[i].Iface < out[j].Iface
	})
	return out
}

func isPrivateRFC1918(ip net.IP) bool {
	return ip[0] == 10 ||
		(ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31) ||
		(ip[0] == 192 && ip[1] == 168)
}

func isCGNAT(ip net.IP) bool {
	return ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127
}

func (h *Handler) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	overview := h.buildOverview(r.Context())
	writeJSON(w, http.StatusOK, overview)
}

func (h *Handler) handleProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	forceFresh := r.URL.Query().Get("fresh") == "1"
	if !forceFresh {
		h.projectsMu.Lock()
		if len(h.projectsCache) > 0 && time.Since(h.projectsAt) < projectsCacheTTL {
			cached := append([]ProjectPathView(nil), h.projectsCache...)
			h.projectsMu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"projects": cached})
			return
		}
		h.projectsMu.Unlock()
	}

	projects := fetchLiveProjects(r.Context(), h.instance)
	if len(projects) > 0 {
		h.projectsMu.Lock()
		h.projectsCache = append([]ProjectPathView(nil), projects...)
		h.projectsAt = time.Now()
		h.projectsMu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

func fileURIToDisplayPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, "?#"); idx >= 0 {
		s = s[:idx]
	}
	if !strings.HasPrefix(strings.ToLower(s), "file://") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	decoded, err := url.PathUnescape(u.Path)
	if err != nil {
		decoded = u.Path
	}
	host := strings.TrimSpace(u.Host)
	if strings.EqualFold(host, "localhost") {
		host = ""
	}
	// Normalize Windows drive path like /C:/foo -> C:/foo
	if len(decoded) >= 3 && decoded[0] == '/' && ((decoded[1] >= 'A' && decoded[1] <= 'Z') || (decoded[1] >= 'a' && decoded[1] <= 'z')) && decoded[2] == ':' {
		return strings.ToUpper(decoded[1:2]) + decoded[2:]
	}
	if host != "" {
		return "//" + host + decoded
	}
	if decoded == "" {
		return "/"
	}
	return decoded
}

func fetchLiveProjects(ctx context.Context, inst *lsproc.Instance) []ProjectPathView {
	if inst == nil {
		return []ProjectPathView{}
	}
	lctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	rawList, err := inst.Call(lctx, "ListProjects", nil)
	if err != nil {
		return []ProjectPathView{}
	}
	var listed struct {
		ProjectIDs []string `json:"projectIds"`
	}
	if err := json.Unmarshal(rawList, &listed); err != nil || len(listed.ProjectIDs) == 0 {
		return []ProjectPathView{}
	}

	out := make([]ProjectPathView, len(listed.ProjectIDs))
	valid := make([]bool, len(listed.ProjectIDs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)

	for i, id := range listed.ProjectIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		wg.Add(1)
		go func(idx int, pid string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			rctx, rcancel := context.WithTimeout(lctx, 2500*time.Millisecond)
			defer rcancel()
			rawProj, err := inst.Call(rctx, "ReadProject", map[string]any{"id": pid})
			if err != nil {
				return
			}
			var parsed struct {
				Project struct {
					ID               string `json:"id"`
					Name             string `json:"name"`
					FolderURI        string `json:"folderUri"`
					RootURI          string `json:"rootUri"`
					RootPath         string `json:"rootPath"`
					Path             string `json:"path"`
					ProjectResources struct {
						Resources []struct {
							FolderURI string `json:"folderUri"`
							URI       string `json:"uri"`
							Path      string `json:"path"`
							GitFolder *struct {
								FolderURI string `json:"folderUri"`
								URI       string `json:"uri"`
							} `json:"gitFolder"`
						} `json:"resources"`
					} `json:"projectResources"`
				} `json:"project"`
			}
			if err := json.Unmarshal(rawProj, &parsed); err != nil {
				return
			}
			p := parsed.Project
			if p.ID == "" {
				p.ID = pid
			}
			candidates := make([]string, 0, len(p.ProjectResources.Resources)+4)
			for _, res := range p.ProjectResources.Resources {
				if res.GitFolder != nil {
					if res.GitFolder.FolderURI != "" {
						candidates = append(candidates, res.GitFolder.FolderURI)
					}
					if res.GitFolder.URI != "" {
						candidates = append(candidates, res.GitFolder.URI)
					}
				}
				if res.FolderURI != "" {
					candidates = append(candidates, res.FolderURI)
				}
				if res.URI != "" {
					candidates = append(candidates, res.URI)
				}
				if res.Path != "" {
					candidates = append(candidates, res.Path)
				}
			}
			for _, f := range []string{p.FolderURI, p.RootURI, p.RootPath, p.Path} {
				if f != "" {
					candidates = append(candidates, f)
				}
			}
			var chosenURI, chosenPath string
			for _, c := range candidates {
				if dp := fileURIToDisplayPath(c); dp != "" {
					chosenURI = c
					chosenPath = dp
					break
				}
			}
			if chosenPath == "" {
				return
			}
			out[idx] = ProjectPathView{
				ID:   p.ID,
				Name: p.Name,
				URI:  chosenURI,
				Path: chosenPath,
			}
			valid[idx] = true
		}(i, id)
	}
	wg.Wait()

	result := make([]ProjectPathView, 0, len(listed.ProjectIDs))
	for i, ok := range valid {
		if ok {
			result = append(result, out[i])
		}
	}
	return result
}

func (h *Handler) handleContext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	convID := strings.TrimSpace(r.URL.Query().Get("conversationId"))
	if !validConvIDRe.MatchString(convID) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "会话参数无效"})
		return
	}
	if !h.canRunContextParser() {
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "conversationId": convID})
		return
	}

	var subagentIDs []string
	if rawSubs := strings.TrimSpace(r.URL.Query().Get("subagentIds")); rawSubs != "" {
		seen := make(map[string]bool)
		for _, part := range strings.Split(rawSubs, ",") {
			sid := strings.TrimSpace(part)
			if sid == "" || sid == convID || seen[sid] || !validConvIDRe.MatchString(sid) {
				continue
			}
			seen[sid] = true
			subagentIDs = append(subagentIDs, sid)
			if len(subagentIDs) >= 16 {
				break
			}
		}
		sort.Strings(subagentIDs)
	}

	appDir := h.appDataDir
	if appDir == "" {
		appDir = filepath.Join(config.GeminiDir(), "antigravity")
	}
	var transcriptMtime int64
	if st, err := os.Stat(filepath.Join(appDir, "brain", convID, ".system_generated", "logs", "transcript.jsonl")); err == nil {
		transcriptMtime = st.ModTime().UnixNano()
	}
	for _, sid := range subagentIDs {
		if st, err := os.Stat(filepath.Join(appDir, "brain", sid, ".system_generated", "logs", "transcript.jsonl")); err == nil {
			if m := st.ModTime().UnixNano(); m > transcriptMtime {
				transcriptMtime = m
			}
		}
	}

	cacheKey := convID
	if len(subagentIDs) > 0 {
		cacheKey = convID + "|" + strings.Join(subagentIDs, ",")
	}

	forceFresh := r.URL.Query().Get("fresh") == "1"
	if !forceFresh {
		h.ctxMu.Lock()
		if cached, ok := h.ctxCache[cacheKey]; ok && time.Since(cached.fetchedAt) < contextCacheTTL && cached.transcript == transcriptMtime {
			payload := cached.payload
			h.ctxMu.Unlock()
			writeJSON(w, http.StatusOK, payload)
			return
		}
		h.ctxMu.Unlock()
	}

	payload, err := h.runContextParser(r.Context(), convID, appDir, subagentIDs)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "conversationId": convID})
		return
	}

	h.ctxMu.Lock()
	if h.ctxCache == nil {
		h.ctxCache = make(map[string]cachedContext)
	}
	if len(h.ctxCache) >= 32 {
		// Evict expired entries first; clear if still full.
		now := time.Now()
		for k, v := range h.ctxCache {
			if now.Sub(v.fetchedAt) >= contextCacheTTL {
				delete(h.ctxCache, k)
			}
		}
		if len(h.ctxCache) >= 32 {
			h.ctxCache = make(map[string]cachedContext)
		}
	}
	h.ctxCache[cacheKey] = cachedContext{fetchedAt: time.Now(), transcript: transcriptMtime, payload: payload}
	h.ctxMu.Unlock()

	writeJSON(w, http.StatusOK, payload)
}

func (h *Handler) runContextParser(ctx context.Context, convID, appDir string, subagentIDs []string) (map[string]any, error) {
	cctx, cancel := context.WithTimeout(ctx, contextBridgeLimit)
	defer cancel()

	const script = `
import { pathToFileURL } from 'node:url';
import { join } from 'node:path';
import { readFileSync } from 'node:fs';

const pluginDir = process.env.AGY_PT_PLUGIN_DIR;
const dataDir = process.env.AGY_PT_DATA_DIR || '';
const appDataDir = process.env.ANTIGRAVITY_APP_DATA_DIR;
const convId = process.argv[1];
const subIds = (process.argv[2] || '').split(',').map(s => s.trim()).filter(Boolean).slice(0, 16);

const { parseSessionData } = await import(pathToFileURL(join(pluginDir, 'lib', 'session-parser.mjs')).href);

let pricingMod = null;
let subagentsMod = null;
try { pricingMod = await import(pathToFileURL(join(pluginDir, 'lib', 'pricing.mjs')).href); } catch {}
try { subagentsMod = await import(pathToFileURL(join(pluginDir, 'lib', 'subagents.mjs')).href); } catch {}

let rates = [];
let pricingMode = 'standard';
if (dataDir) {
  try {
    const s = JSON.parse(readFileSync(join(dataDir, 'settings.json'), 'utf8'));
    if (s && typeof s.pricingMode === 'string' && s.pricingMode) pricingMode = s.pricingMode;
  } catch {}
}
if (pricingMod && typeof pricingMod.createPricingStore === 'function' && dataDir) {
  try {
    const store = pricingMod.createPricingStore(dataDir, { home: process.env.HOME || '', env: process.env });
    rates = store.get()?.rates || [];
  } catch {}
}
const pricingOptions = { pricingMode, date: new Date().toISOString().slice(0, 10) };
const calcCost = reqs => {
  if (!Array.isArray(reqs)) return null;
  if (subagentsMod && typeof subagentsMod.estimateRequestsCost === 'function') {
    try { return subagentsMod.estimateRequestsCost(reqs, rates, pricingOptions); } catch {}
  }
  return null;
};

const data = parseSessionData(convId, { includeSessions: false, strict: true, includeToolDetails: false, appDataDir });
const cw = data?.contextWindow || {};
const tel = data?.telemetry || {};
const categories = Array.isArray(cw.categories)
  ? cw.categories.map(c => ({
      key: c.key,
      label: c.label,
      tokens: c.tokens,
      percent: c.percent,
      tone: c.tone
    }))
  : [];

const mainCostUsd = calcCost(data?.requests);
const telemetry = {
  turnCount: tel.turnCount ?? 0,
  stepCount: tel.stepCount ?? 0,
  actualModel: data?.latestResponseModel || data?.modelName || '',
  totalTokens: tel.totalTokens ?? 0,
  inputTokens: tel.inputTokens ?? 0,
  cacheReadTokens: tel.cacheReadTokens ?? 0,
  outputTokens: tel.outputTokens ?? 0,
  cacheHitPercent: tel.cacheHitPercent ?? null,
  tps: tel.tps ?? null,
  peakTps: tel.peakTps ?? null,
  latestTps: tel.latestTps ?? null,
  modelTimeMs: tel.modelTimeMs ?? 0,
  toolTimeMs: tel.toolTimeMs ?? 0,
  avgTtftMs: tel.avgTtftMs ?? null,
  requestCount: tel.requestCount ?? 0,
  toolCount: tel.toolCount ?? 0,
  errorCount: tel.errorCount ?? 0,
  costUsd: mainCostUsd
};

const summarizedSubs = [];
for (const sid of subIds) {
  try {
    const sp = parseSessionData(sid, { includeSessions: false, strict: true, includeToolDetails: false, appDataDir });
    if (!sp || !sp.conversationId) continue;
    if (subagentsMod && typeof subagentsMod.summarizeSubagentSession === 'function') {
      const sum = subagentsMod.summarizeSubagentSession(sp, rates, pricingOptions);
      if (sum) summarizedSubs.push(sum);
    } else {
      summarizedSubs.push({
        conversationId: sp.conversationId,
        modelName: sp.modelName || '',
        shortModel: '',
        contextWindow: sp.contextWindow || {},
        telemetry: sp.telemetry || {},
        costUsd: calcCost(sp.requests)
      });
    }
  } catch {}
}

let subagentTotals = null;
if (summarizedSubs.length > 0) {
  if (subagentsMod && typeof subagentsMod.aggregateSubagentTotals === 'function') {
    const agg = subagentsMod.aggregateSubagentTotals(summarizedSubs);
    subagentTotals = {
      count: agg.count,
      totalTokens: agg.totalTokens,
      requestCount: agg.requestCount,
      toolCount: agg.toolCount,
      cacheHitPercent: agg.cacheHitPercent,
      costUsd: agg.costUsd
    };
  } else {
    let totalTokens = 0, requestCount = 0, toolCount = 0, inputTokens = 0, cacheReadTokens = 0;
    for (const s of summarizedSubs) {
      totalTokens += Number(s.telemetry?.totalTokens) || 0;
      requestCount += Number(s.telemetry?.requestCount) || 0;
      toolCount += Number(s.telemetry?.toolCount) || 0;
      inputTokens += Number(s.telemetry?.inputTokens) || 0;
      cacheReadTokens += Number(s.telemetry?.cacheReadTokens) || 0;
    }
    const totalIn = inputTokens + cacheReadTokens;
    subagentTotals = {
      count: summarizedSubs.length,
      totalTokens,
      requestCount,
      toolCount,
      cacheHitPercent: totalIn > 0 ? Number((cacheReadTokens / totalIn * 100).toFixed(1)) : null,
      costUsd: null
    };
  }
}

const subagents = summarizedSubs.map(s => ({
  id: s.conversationId,
  modelName: s.modelName || '',
  shortModel: s.shortModel || '',
  usedTokens: s.contextWindow?.usedTokens ?? 0,
  maxTokens: s.contextWindow?.maxTokens ?? null,
  usedPercent: s.contextWindow?.usedPercent ?? null,
  totalTokens: s.telemetry?.totalTokens ?? 0,
  cacheHitPercent: s.telemetry?.cacheHitPercent ?? null,
  tps: s.telemetry?.tps ?? null,
  costUsd: s.costUsd ?? null
}));

console.log(JSON.stringify({
  available: true,
  conversationId: data?.conversationId || convId,
  modelName: data?.modelName || '',
  latestResponseModel: data?.latestResponseModel || '',
  contextWindow: {
    usedTokens: cw.usedTokens ?? 0,
    maxTokens: cw.maxTokens ?? null,
    estimatedUsedTokens: cw.estimatedUsedTokens ?? 0,
    usedPercent: cw.usedPercent ?? null,
    freePercent: cw.freePercent ?? null,
    compactedPending: Boolean(cw.compactedPending),
    preCompactPercent: cw.preCompactPercent ?? null,
    compactions: cw.compactions ?? 0,
    source: cw.source || '',
    inputTokens: cw.inputTokens ?? 0,
    cacheReadTokens: cw.cacheReadTokens ?? 0,
    outputTokens: cw.outputTokens ?? 0,
    categories
  },
  telemetry,
  subagents,
  subagentTotals
}));
`
	cmd := exec.CommandContext(cctx, "node", "--input-type=module", "-e", script, convID, strings.Join(subagentIDs, ","))
	cmd.Env = append(os.Environ(),
		"AGY_PT_PLUGIN_DIR="+h.pluginDir,
		"AGY_PT_DATA_DIR="+h.dataDir,
		"ANTIGRAVITY_APP_DATA_DIR="+appDir,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "{") {
			var parsed map[string]any
			if jerr := json.Unmarshal([]byte(line), &parsed); jerr == nil {
				return parsed, nil
			}
		}
	}
	return nil, errors.New("empty parser output")
}

func validSidebarProjectLimit(v int) bool {
	switch v {
	case 0, 1, 2, 3, 4, 5, 10, -1:
		return true
	default:
		return false
	}
}

func (h *Handler) readPowertoolsSettingsDefaults() (hideClaude bool, sidebarLimit int) {
	if h.dataDir == "" {
		return false, 0
	}
	data, err := os.ReadFile(filepath.Join(h.dataDir, "settings.json"))
	if err != nil {
		return false, 0
	}
	var parsed struct {
		HideClaudeQuota     bool `json:"hideClaudeQuota"`
		SidebarProjectLimit int  `json:"sidebarProjectLimit"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return false, 0
	}
	if validSidebarProjectLimit(parsed.SidebarProjectLimit) {
		sidebarLimit = parsed.SidebarProjectLimit
	}
	return parsed.HideClaudeQuota, sidebarLimit
}

func (h *Handler) buildOverview(ctx context.Context) OverviewResponse {
	hideClaude, sidebarLimit := h.readPowertoolsSettingsDefaults()
	resp := OverviewResponse{
		CanSwitch:           h.canRunNodeBridge(),
		HasI18n:             h.hasI18n(),
		HideClaudeQuota:     hideClaude,
		SidebarProjectLimit: sidebarLimit,
		FetchedAtMs:         time.Now().UnixMilli(),
	}

	var wg sync.WaitGroup
	var liveGroups []QuotaGroup
	var curEmail, curName string
	var curTier tierInfo

	if h.instance != nil {
		wg.Add(2)
		go func() {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			liveGroups = fetchLiveQuota(cctx, h.instance)
		}()
		go func() {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			curEmail, curName, curTier = fetchLiveUserStatus(cctx, h.instance)
		}()
	}

	accounts := h.readStoredAccounts()
	wg.Wait()

	resolvedCurrentTier := curTier
	resp.CurrentEmail = curEmail
	resp.CurrentName = curName
	resp.LiveGroups = sortQuotaGroups(liveGroups)

	// Overlay real-time quota and tier enrichment onto the active account in the list.
	matchedActive := false
	for i := range accounts {
		isActive := accounts[i].Active
		if curEmail != "" && strings.EqualFold(accounts[i].Email, curEmail) {
			isActive = true
		} else if curEmail != "" {
			isActive = false
		}
		accounts[i].Active = isActive
		if isActive {
			matchedActive = true
			if len(liveGroups) > 0 {
				accounts[i].Groups = liveGroups
			}
			merged := mergeTierInfo(accounts[i].rawTier, curTier)
			accounts[i].rawTier = merged
			resolvedCurrentTier = mergeTierInfo(curTier, merged)
			applyTierIdentity(&accounts[i], merged)
		}
		accounts[i].Groups = sortQuotaGroups(accounts[i].Groups)
	}
	curID := resolveSubscriptionIdentity(resolvedCurrentTier)
	resp.CurrentPlan = curID.Label
	resp.CurrentPlanShort = curID.ShortLabel
	if curID.Label != "" || curID.ShortLabel != "" {
		resp.CurrentPlanStyle = curID.Style
		resp.CurrentPlanMultiplier = curID.Multiplier
	}
	if !matchedActive && curEmail != "" && len(liveGroups) > 0 {
		av := AccountView{
			ID:            "current",
			Email:         curEmail,
			Name:          curName,
			Active:        true,
			HasCredential: true,
			Groups:        sortQuotaGroups(liveGroups),
			rawTier:       resolvedCurrentTier,
		}
		applyTierIdentity(&av, resolvedCurrentTier)
		accounts = append([]AccountView{av}, accounts...)
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		if accounts[i].Active != accounts[j].Active {
			return accounts[i].Active
		}
		return strings.ToLower(accounts[i].Email) < strings.ToLower(accounts[j].Email)
	})
	resp.Accounts = accounts
	return resp
}

func quotaGroupRank(g QuotaGroup) int {
	combined := strings.ToLower(g.DisplayName)
	for _, b := range g.Buckets {
		combined += " " + strings.ToLower(b.BucketID)
	}
	switch {
	case strings.Contains(combined, "gemini"):
		return 0
	case strings.Contains(combined, "claude") || strings.Contains(combined, "gpt") || strings.Contains(combined, "3p"):
		return 1
	case strings.Contains(combined, "argon"):
		return 2
	default:
		return 3
	}
}

func sortQuotaGroups(in []QuotaGroup) []QuotaGroup {
	if len(in) == 0 {
		return in
	}
	out := make([]QuotaGroup, len(in))
	for i, g := range in {
		bs := append([]QuotaBucket(nil), g.Buckets...)
		sort.SliceStable(bs, func(a, b int) bool {
			wa := 1
			if bs[a].Window == "5h" {
				wa = 0
			}
			wb := 1
			if bs[b].Window == "5h" {
				wb = 0
			}
			if wa != wb {
				return wa < wb
			}
			return bs[a].BucketID < bs[b].BucketID
		})
		g.Buckets = bs
		out[i] = g
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := quotaGroupRank(out[i]), quotaGroupRank(out[j])
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(out[i].DisplayName) < strings.ToLower(out[j].DisplayName)
	})
	return out
}

func fetchLiveQuota(ctx context.Context, inst *lsproc.Instance) []QuotaGroup {
	raw, err := inst.Call(ctx, "RetrieveUserQuotaSummary", nil)
	if err != nil {
		return nil
	}
	var parsed struct {
		Response struct {
			Groups []struct {
				DisplayName string `json:"displayName"`
				Buckets     []struct {
					BucketID          string   `json:"bucketId"`
					Window            string   `json:"window"`
					RemainingFraction *float64 `json:"remainingFraction"`
					ResetTime         string   `json:"resetTime"`
					Description       string   `json:"description"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	out := make([]QuotaGroup, 0, len(parsed.Response.Groups))
	for _, g := range parsed.Response.Groups {
		if g.DisplayName == "" {
			continue
		}
		buckets := make([]QuotaBucket, 0, len(g.Buckets))
		for _, b := range g.Buckets {
			win := b.Window
			if win == "" {
				if strings.Contains(strings.ToLower(b.BucketID), "weekly") {
					win = "weekly"
				} else {
					win = "5h"
				}
			}
			var resetMs *int64
			if b.ResetTime != "" {
				if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil {
					ms := t.UnixMilli()
					resetMs = &ms
				}
			}
			buckets = append(buckets, QuotaBucket{
				BucketID:          b.BucketID,
				Window:            win,
				RemainingFraction: b.RemainingFraction,
				ResetTimeMs:       resetMs,
				Description:       b.Description,
			})
		}
		out = append(out, QuotaGroup{DisplayName: g.DisplayName, Buckets: buckets})
	}
	return out
}

func applyTierIdentity(av *AccountView, t tierInfo) {
	id := resolveSubscriptionIdentity(t)
	av.TierName = id.Label
	av.TierShort = id.ShortLabel
	if id.Label != "" || id.ShortLabel != "" {
		av.TierStyle = id.Style
		av.TierMultiplier = id.Multiplier
	} else {
		av.TierStyle = ""
		av.TierMultiplier = 0
	}
}

func fetchLiveUserStatus(ctx context.Context, inst *lsproc.Instance) (email, name string, tier tierInfo) {
	raw, err := inst.Call(ctx, "GetUserStatus", nil)
	if err != nil {
		return "", "", tierInfo{}
	}
	var parsed struct {
		UserStatus struct {
			Email      string `json:"email"`
			Name       string `json:"name"`
			PlanStatus struct {
				PlanInfo struct {
					PlanName string `json:"planName"`
				} `json:"planInfo"`
			} `json:"planStatus"`
			UserTier tierInfo `json:"userTier"`
		} `json:"userStatus"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", "", tierInfo{}
	}
	tier = parsed.UserStatus.UserTier
	if strings.TrimSpace(tier.Name) == "" {
		tier.Name = strings.TrimSpace(parsed.UserStatus.PlanStatus.PlanInfo.PlanName)
	}
	return parsed.UserStatus.Email, parsed.UserStatus.Name, tier
}

func (h *Handler) readStoredAccounts() []AccountView {
	data, err := os.ReadFile(filepath.Join(h.dataDir, "accounts.json"))
	if err != nil {
		return nil
	}
	var raw struct {
		ActiveID string `json:"activeId"`
		Accounts []struct {
			ID            string       `json:"id"`
			Email         string       `json:"email"`
			Name          string       `json:"name"`
			Alias         string       `json:"alias"`
			Source        string       `json:"source"`
			Disabled      bool         `json:"disabled"`
			HasCredential bool         `json:"hasCredential"`
			Quarantined   bool         `json:"quarantined"`
			LastUsedAtMs  int64        `json:"lastUsedAtMs"`
			Tier          *tierInfo    `json:"tier"`
			Groups        []QuotaGroup `json:"groups"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	out := make([]AccountView, 0, len(raw.Accounts))
	for _, a := range raw.Accounts {
		if a.Source == "preview" || strings.HasPrefix(a.ID, "preview-") || a.Email == "" {
			continue
		}
		var ti tierInfo
		if a.Tier != nil {
			ti = *a.Tier
		}
		av := AccountView{
			ID:            a.ID,
			Email:         a.Email,
			Name:          a.Name,
			Alias:         a.Alias,
			Active:        a.ID == raw.ActiveID,
			Disabled:      a.Disabled,
			HasCredential: a.HasCredential,
			Quarantined:   a.Quarantined,
			LastUsedAtMs:  a.LastUsedAtMs,
			Groups:        a.Groups,
			rawTier:       ti,
		}
		applyTierIdentity(&av, ti)
		out = append(out, av)
	}
	return out
}

func (h *Handler) handleRefreshQuotas(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	if !h.canRunNodeBridge() {
		// Fall back cleanly to live current-account quota only.
		writeJSON(w, http.StatusOK, h.buildOverview(r.Context()))
		return
	}

	h.opMu.Lock()
	defer h.opMu.Unlock()

	if _, err := h.runPowertoolsBridge(r.Context(), "refresh", ""); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, h.buildOverview(r.Context()))
}

func (h *Handler) handleSwitchAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	if !h.canRunNodeBridge() {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "当前主机未检测到 agy-powertools 账号管理插件"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	var req struct {
		AccountID string `json:"accountId"`
	}
	if err := json.Unmarshal(body, &req); err != nil || !validAccountIDRe.MatchString(req.AccountID) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "账号参数无效"})
		return
	}

	// Verify accountId exists in stored accounts before invoking Node.
	found := false
	for _, a := range h.readStoredAccounts() {
		if a.ID == req.AccountID {
			found = true
			if a.Disabled {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "该账号已禁用，无法切换"})
				return
			}
			if a.Quarantined || !a.HasCredential {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "该账号暂无有效本地凭证，请先在桌面端重新登录"})
				return
			}
			break
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "未找到该账号"})
		return
	}

	h.opMu.Lock()
	defer h.opMu.Unlock()

	res, err := h.runPowertoolsBridge(r.Context(), "switch", req.AccountID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) runPowertoolsBridge(ctx context.Context, action, accountID string) (map[string]any, error) {
	cctx, cancel := context.WithTimeout(ctx, nodeBridgeTimeout)
	defer cancel()

	// Runs against the user's installed agy-powertools ESM modules without
	// exposing any secrets; all paths and arguments are passed via env/argv.
	const script = `
import { pathToFileURL } from 'node:url';
import { join } from 'node:path';

const pluginDir = process.env.AGY_PT_PLUGIN_DIR;
const dataDir = process.env.AGY_PT_DATA_DIR;
const home = process.env.HOME || '';
const action = process.argv[1];
const accountId = process.argv[2] || '';

const accountsMod = await import(pathToFileURL(join(pluginDir, 'lib', 'accounts.mjs')).href);
const launcherMod = await import(pathToFileURL(join(pluginDir, 'lib', 'launcher.mjs')).href);

const relaunch = async (opts = {}) => {
  const scheduled = launcherMod.scheduleRelaunchWithDebugPort({ dataDir, home, ...opts });
  return await launcherMod.verifyRelaunchStarted(scheduled, { dataDir });
};

const store = accountsMod.createAccountsStore(dataDir, { relaunch });

if (action === 'refresh') {
  const r = await store.refreshLocalQuotas({});
  console.log(JSON.stringify({ ok: true, refreshed: r?.refreshed ?? true }));
} else if (action === 'switch') {
  const r = await store.switchAccount(accountId, { auto: false, triggerRelaunch: true });
  console.log(JSON.stringify({
    ok: r?.ok !== false,
    unchanged: Boolean(r?.unchanged),
    relaunching: Boolean(r?.relaunch?.scheduled && !r?.relaunch?.manualRestartRequired),
    manualRestartRequired: Boolean(r?.relaunch?.manualRestartRequired),
    message: r?.unchanged ? '当前已是该账号' : '已切换账号，桌面端正在重启并自动重连'
  }));
} else {
  throw new Error('unsupported action');
}
`
	cmd := exec.CommandContext(cctx, "node", "--input-type=module", "-e", script, action, accountID)
	cmd.Env = append(os.Environ(),
		"AGY_PT_PLUGIN_DIR="+h.pluginDir,
		"AGY_PT_DATA_DIR="+h.dataDir,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		// Keep error readable for end users.
		lines := strings.Split(msg, "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "Error:") {
				return nil, errors.New(strings.TrimSpace(strings.TrimPrefix(line, "Error:")))
			}
		}
		return nil, fmt.Errorf("操作失败：%s", lines[len(lines)-1])
	}

	// Parse last JSON line from stdout.
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "{") {
			var parsed map[string]any
			if jerr := json.Unmarshal([]byte(line), &parsed); jerr == nil {
				return parsed, nil
			}
		}
	}
	return map[string]any{"ok": true}, nil
}

func fileStamp(path string) string {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return "none"
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
}

func (h *Handler) handleMobileManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	var src BundleManifestSource
	if h.bundleSource != nil {
		src = h.bundleSource(r.Context())
	}
	i18nStamp := fileStamp(h.i18nFilePath())
	zhTWStamp := fileStamp(filepath.Join(h.pluginDir, "lib", "zh-tw.mjs"))

	sum := sha256.New()
	for _, part := range []string{
		src.CacheKey,
		src.MainJSETag,
		src.HTMLHash,
		ClientScriptURL,
		webpush.ClientScriptURL,
		customplugins.LoaderURL,
		i18nStamp,
		zhTWStamp,
	} {
		sum.Write([]byte(part))
		sum.Write([]byte{0})
	}
	bundleVersion := hex.EncodeToString(sum.Sum(nil)[:8])

	mainJSPath := "/main.js"
	if src.CacheKey != "" {
		mainJSPath = "/main.js?agy=" + url.QueryEscape(src.CacheKey)
	}
	preloadPaths := []string{
		"/",
		mainJSPath,
		ClientScriptURL,
		webpush.ClientScriptURL,
		customplugins.LoaderURL,
		I18nScriptPath,
		ZhTWScriptPath,
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": 1,
		"bundleVersion": bundleVersion,
		"cacheKey":      src.CacheKey,
		"mainJsPath":    mainJSPath,
		"mainJsEtag":    src.MainJSETag,
		"htmlHash":      src.HTMLHash,
		"csrfToken":     src.CSRFToken,
		"preloadPaths":  preloadPaths,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
