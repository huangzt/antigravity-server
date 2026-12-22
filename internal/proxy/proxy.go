// Package proxy forwards requests to the language server and rewrites the web
// bundle on the way back.
//
// Streaming matters here: agent responses arrive as long-lived chunked bodies, so
// the proxy flushes immediately and never buffers. Compression is only declined
// for the two documents that get patched, leaving every other asset to pass
// through untouched.
package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AFSlayer/antigravity-server/internal/auth"
	"github.com/AFSlayer/antigravity-server/internal/httpenc"
	"github.com/AFSlayer/antigravity-server/internal/patches"
	"github.com/AFSlayer/antigravity-server/internal/powertools"
	"github.com/AFSlayer/antigravity-server/internal/webpush"
)

const mainJSGzipMinBytes = 4096

type clientAcceptsGzipKey struct{}

func withClientAcceptsGzip(ctx context.Context, accepts bool) context.Context {
	return context.WithValue(ctx, clientAcceptsGzipKey{}, accepts)
}

func clientAcceptsGzip(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(clientAcceptsGzipKey{}).(bool)
	return v
}

// BundleSnapshot describes the currently cached patched frontend bundle metadata
// used by the mobile offline cache manifest endpoint.
type BundleSnapshot struct {
	CacheKey    string
	MainJSETag  string
	MainJSReady bool
	HTMLHash    string
	CSRFToken   string
}

// ReportFunc receives the patch outcome the first time each document is served.
type ReportFunc func(target patches.Target, report patches.Report)

// Options configures a Proxy.
type Options struct {
	TargetPort int
	// TargetScheme is "https" or "http". Empty defaults to "https".
	TargetScheme    string
	TargetCSRFToken string
	// ForbiddenPorts lists local listener ports (such as the public HTTP port
	// and loopback control panel port) that sidecar routing must never dial.
	ForbiddenPorts []int
	PublicURL      string
	TrustedProxies []*net.IPNet
	// DisableWSRelay passes the RPC WebSocket through untouched instead of
	// terminating and compressing it in the proxy.
	DisableWSRelay bool
	// ValidateSession reports whether an agy_session cookie value is still active.
	// When set, revoking or expiring a parent session immediately invalidates any
	// sandboxed sidecar capabilities minted from it.
	ValidateSession func(token string) bool
	// ResolveSidecarHost optionally resolves the exact loopback IP literal
	// ("127.0.0.1" or "::1") owned by the language server process tree for port
	// when a sidecar entry specifies an ambiguous "localhost" host.
	ResolveSidecarHost func(ctx context.Context, port int, urlHost string) (dialHost string, ok bool)
	Patch              patches.Options
	OnReport           ReportFunc
}

// Proxy is a patching reverse proxy in front of one language server.
type Proxy struct {
	handler             *httputil.ReverseProxy
	transport           *http.Transport
	sidecarTransport    *http.Transport
	target              *url.URL
	opts                Options
	reported            sync.Map
	activeConns         atomic.Int64
	activeHTTPReqs      atomic.Int64
	activePassthroughWS atomic.Int64
	lastActivityNs      atomic.Int64
	mainJSMu            sync.RWMutex
	cachedMainJS        []byte
	cachedMainJSGzip    []byte
	cachedMainTag       string

	htmlMu              sync.RWMutex
	cachedHTML          []byte
	cachedHTMLHash      string
	cachedHTMLMissingWS bool

	closed    chan struct{}
	closeOnce sync.Once

	sidecarMu        sync.Mutex
	sidecarAllowed   map[int]string
	sidecarReserved  map[int]struct{}
	sidecarFreePorts map[int]time.Time
	sidecarCachedAt  time.Time
	sidecarLastProbe time.Time
	sidecarLastErr   error
	sidecarInflight  chan struct{}
	// sidecarBackgroundRefresh is set while a GetSidecars call started for
	// an expired list runs.
	sidecarBackgroundRefresh bool
	// sidecarRPCTimeout bounds a GetSidecars call; a field so a test can
	// shorten it for its own proxy.
	sidecarRPCTimeout      time.Duration
	sidecarInflightStarted time.Time

	sidecarCapMu sync.Mutex
	sidecarCaps  map[string]*sidecarCapSession

	// wsTransportMissing remembers the last main.js outcome for the HTML patches.
	wsTransportMissing atomic.Bool
}

// New builds a Proxy targeting the language server on opts.TargetPort.
func New(opts Options) (*Proxy, error) {
	scheme := "https"
	if strings.EqualFold(opts.TargetScheme, "http") {
		scheme = "http"
	}
	target, err := url.Parse(fmt.Sprintf("%s://127.0.0.1:%d", scheme, opts.TargetPort))
	if err != nil {
		return nil, err
	}

	p := &Proxy{
		opts:        opts,
		target:      target,
		closed:      make(chan struct{}),
		sidecarCaps: make(map[string]*sidecarCapSession),
	}
	p.touchActivity()

	rp := httputil.NewSingleHostReverseProxy(target)
	rp.FlushInterval = -1
	p.transport = &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		DisableCompression:  true,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	}
	rp.Transport = p.transport
	p.sidecarTransport = newSidecarTransport()
	p.sidecarRPCTimeout = defaultSidecarRPCTimeout

	host := target.Host
	base := rp.Director
	rp.Director = func(req *http.Request) {
		req.Header.Del("X-Original-Origin")
		if orig := strings.TrimSpace(req.Header.Get("Origin")); orig != "" && p.sameOriginRequest(req) {
			req.Header.Set("X-Original-Origin", orig)
		}
		if clientHost := p.trustedForwardedHost(req); clientHost != "" {
			req.Header.Set("X-Client-Host", clientHost)
		} else if safeHost := auth.SanitizeHostPort(req.Host); safeHost != "" {
			req.Header.Set("X-Client-Host", safeHost)
		} else {
			req.Header.Del("X-Client-Host")
		}
		base(req)
		req.Host = host
		req.Header.Set("Origin", target.String())

		if p.opts.TargetCSRFToken != "" {
			req.Header.Set("x-codeium-csrf-token", p.opts.TargetCSRFToken)
		}

		if wantsPatch(req) {
			req.Header.Del("Accept-Encoding")
			// The browser's validators describe the patched bytes, not the
			// upstream ones, so always fetch a full body to patch.
			req.Header.Del("If-None-Match")
			req.Header.Del("If-Modified-Since")
		}
	}

	rp.ModifyResponse = p.modifyResponse
	rp.ErrorHandler = errorHandler

	p.handler = rp
	return p, nil
}

// Handler returns the HTTP handler to mount, tracking in-flight streams and activity for idle detection.
func (p *Proxy) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		settleProtocolSwitch(r)
		isWS := isWebSocketUpgrade(r)
		isSidecar := strings.HasPrefix(r.URL.Path, SidecarPrefix)
		isRelayWS := isWS && r.URL.Path == relayPath && !p.opts.DisableWSRelay
		isPassthroughWS := isWS && !isRelayWS && !isSidecar
		p.activeConns.Add(1)
		var releaseHTTPOnce sync.Once
		releaseHTTPReq := func() {
			if !isWS {
				releaseHTTPOnce.Do(func() {
					p.activeHTTPReqs.Add(-1)
				})
			}
		}
		if !isWS {
			p.activeHTTPReqs.Add(1)
		} else if isPassthroughWS {
			p.activePassthroughWS.Add(1)
		}
		p.touchActivity()
		defer func() {
			if !isWS {
				releaseHTTPReq()
				p.touchActivity()
			} else if isPassthroughWS {
				p.activePassthroughWS.Add(-1)
				p.touchActivity()
			}
			p.activeConns.Add(-1)
		}()

		if isSidecar {
			p.serveSidecar(w, r, releaseHTTPReq)
			return
		}

		if isWS && !p.sameOriginUpgrade(r) {
			http.Error(w, "cross-origin WebSocket upgrade rejected", http.StatusForbidden)
			return
		}
		if !isWS && isStateChangingHTTP(r.Method) && !p.sameOriginRequest(r) {
			http.Error(w, "cross-origin request rejected", http.StatusForbidden)
			return
		}

		if isRelayWS {
			p.relayWebSocket(w, r)
			return
		}

		// Fast-path: Serve pre-warmed / cached main.js immediately from memory (0ms latency)
		if r.URL.Path == "/main.js" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if p.redirectStaleBundle(w, r) {
				return
			}
			cached, cachedGz, tag := p.cachedBundle()
			if cached != nil {
				setBundleValidators(w.Header(), tag)
				httpenc.AddVary(w.Header())
				if etagMatches(r.Header.Get("If-None-Match"), tag) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				out := cached
				if len(cachedGz) > 0 && httpenc.AcceptsGzip(r.Header.Get("Accept-Encoding")) {
					w.Header().Set("Content-Encoding", "gzip")
					out = cachedGz
				}
				w.Header().Set("Content-Type", "application/javascript")
				w.Header().Set("Content-Length", strconv.Itoa(len(out)))
				if r.Method == http.MethodGet {
					_, _ = w.Write(out)
				}
				return
			}
		}

		// Fast-path: Serve cached patched root HTML immediately from memory (0ms latency)
		if r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) && strings.Contains(r.Header.Get("Accept"), "text/html") {
			if html := p.cachedRootHTML(); html != nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Length", strconv.Itoa(len(html)))
				if r.Method == http.MethodGet {
					_, _ = w.Write(html)
				}
				return
			}
		}

		if wantsPatch(r) && httpenc.AcceptsGzip(r.Header.Get("Accept-Encoding")) {
			r = r.WithContext(withClientAcceptsGzip(r.Context(), true))
		}
		p.handler.ServeHTTP(w, r)
	})
}

func (p *Proxy) touchActivity() {
	p.lastActivityNs.Store(time.Now().UnixNano())
}

// ActiveConnections returns the number of currently active in-flight requests or streams.
func (p *Proxy) ActiveConnections() int64 {
	return p.activeConns.Load()
}

// LastActivity returns the timestamp of the most recent request initiation or completion.
func (p *Proxy) LastActivity() time.Time {
	ns := p.lastActivityNs.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

// IsIdle returns true if there are zero active HTTP requests or pass-through
// WebSockets and no request or WebSocket data frame activity has occurred for
// at least the specified threshold duration.
func (p *Proxy) IsIdle(threshold time.Duration) bool {
	if p.activeHTTPReqs.Load() != 0 || p.activePassthroughWS.Load() != 0 {
		return false
	}
	last := p.LastActivity()
	if last.IsZero() {
		return true
	}
	return time.Since(last) >= threshold
}

func isStateChangingHTTP(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

func wantsPatch(req *http.Request) bool {
	if req.URL.Path == "/main.js" {
		return true
	}
	return strings.Contains(req.Header.Get("Accept"), "text/html")
}

// targetFor decides whether a response should be patched. Encoded bodies are
// skipped rather than mangled, and skipping also suppresses a misleading
// "anchor not found" report.
func targetFor(resp *http.Response) (patches.Target, bool) {
	if resp.Request == nil || resp.StatusCode != http.StatusOK {
		return 0, false
	}
	if resp.Header.Get("Content-Encoding") != "" {
		return 0, false
	}

	if resp.Request.URL.Path == "/main.js" {
		return patches.MainJS, true
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		return patches.HTML, true
	}
	return 0, false
}

func (p *Proxy) modifyResponse(resp *http.Response) error {
	// Restore CORS Access-Control-Allow-Origin header if overwritten by internal upstream loopback target
	if resp.Request != nil {
		if acao := resp.Header.Get("Access-Control-Allow-Origin"); acao != "" {
			orig := resp.Request.Header.Get("X-Original-Origin")
			if orig == "" {
				proto := "http"
				if auth.RequestIsSecure(resp.Request, p.opts.TrustedProxies) {
					proto = "https"
				}
				if host := auth.SanitizeHostPort(resp.Request.Header.Get("X-Client-Host")); host != "" {
					orig = proto + "://" + host
				}
			}
			if orig != "" {
				resp.Header.Set("Access-Control-Allow-Origin", orig)
			}
		}
	}

	target, ok := targetFor(resp)
	if !ok {
		if resp.StatusCode == http.StatusOK && resp.Request != nil && (resp.Request.Method == http.MethodGet || resp.Request.Method == http.MethodHead) && isCacheableStaticAsset(resp.Request.URL.Path) {
			resp.Header.Set("Cache-Control", staticAssetCacheControl)
		}
		return nil
	}

	if target == patches.MainJS {
		cached, cachedGz, tag := p.cachedBundle()
		if cached != nil {
			_ = resp.Body.Close()
			setBundleValidators(resp.Header, tag)
			httpenc.AddVary(resp.Header)
			out := cached
			if len(cachedGz) > 0 && resp.Request != nil && clientAcceptsGzip(resp.Request.Context()) {
				resp.Header.Set("Content-Encoding", "gzip")
				out = cachedGz
			} else {
				resp.Header.Del("Content-Encoding")
			}
			resp.Body = io.NopCloser(bytes.NewReader(out))
			resp.ContentLength = int64(len(out))
			resp.Header.Set("Content-Length", strconv.Itoa(len(out)))
			resp.Header.Set("Content-Type", "application/javascript")
			return nil
		}
	}

	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return err
	}

	opts := p.opts.Patch
	if target == patches.HTML {
		opts.WebSocketTransportMissing = p.wsTransportMissing.Load()
	}
	patched, report := patches.Apply(target, body, opts)
	if target == patches.HTML {
		if p.opts.TargetCSRFToken != "" {
			patched = injectAppConfigCSRFToken(patched, p.opts.TargetCSRFToken)
		}
		patched = injectWebPushClientScript(patched)
		patched = injectPowertoolsClientScript(patched)
	}
	if target == patches.MainJS {
		p.wsTransportMissing.Store(transportPatchMissing(report))
	}
	p.report(target, report)

	var tag string
	var gz []byte
	if target == patches.MainJS {
		tag = bundleETag(patched)
		if len(patched) >= mainJSGzipMinBytes {
			gz = gzipBytes(patched)
		}
		if resp.Request != nil && resp.Request.Method == http.MethodGet && len(body) > 0 {
			p.mainJSMu.Lock()
			p.cachedMainJS = patched
			p.cachedMainJSGzip = gz
			p.cachedMainTag = tag
			p.mainJSMu.Unlock()
		}
	} else if target == patches.HTML && resp.Request != nil && resp.Request.Method == http.MethodGet && resp.Request.URL.Path == "/" && len(body) > 0 {
		htmlHash := shortContentHash(normalizeHTMLForHash(patched))
		p.htmlMu.Lock()
		p.cachedHTML = patched
		p.cachedHTMLHash = htmlHash
		p.cachedHTMLMissingWS = opts.WebSocketTransportMissing
		p.htmlMu.Unlock()
	}

	outBody := patched
	if target == patches.HTML {
		resp.Header.Set("Cache-Control", "no-store")
		resp.Header.Del("ETag")
		resp.Header.Del("Last-Modified")
	} else {
		setBundleValidators(resp.Header, tag)
		httpenc.AddVary(resp.Header)
		if len(gz) > 0 && resp.Request != nil && clientAcceptsGzip(resp.Request.Context()) {
			resp.Header.Set("Content-Encoding", "gzip")
			outBody = gz
		}
	}

	resp.Body = io.NopCloser(bytes.NewReader(outBody))
	resp.ContentLength = int64(len(outBody))
	resp.Header.Set("Content-Length", strconv.Itoa(len(outBody)))

	return nil
}

// emptyAppConfigCSRFRe matches an empty csrfToken field in window.__APP_CONFIG__,
// which Antigravity 2.34+ desktop language_server emits when started by the
// desktop app (causing main.js to throw "Missing LS CSRF token cookie" in a
// remote browser).
var emptyAppConfigCSRFRe = regexp.MustCompile(`"csrfToken"\s*:\s*""`)

// anyAppConfigCSRFRe matches any quoted csrfToken field value so HTML hashing
// ignores per-restart CSRF rotation when computing the offline bundle version.
var anyAppConfigCSRFRe = regexp.MustCompile(`"csrfToken"\s*:\s*"(?:\\.|[^"\\])*"`)

func normalizeHTMLForHash(html []byte) []byte {
	if !bytes.Contains(html, []byte("__APP_CONFIG__")) {
		return html
	}
	return anyAppConfigCSRFRe.ReplaceAll(html, []byte(`"csrfToken":""`))
}

func shortContentHash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:8])
}

func gzipBytes(src []byte) []byte {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		return nil
	}
	if _, err := gw.Write(src); err != nil {
		_ = gw.Close()
		return nil
	}
	if err := gw.Close(); err != nil {
		return nil
	}
	return buf.Bytes()
}

// injectAppConfigCSRFToken populates an empty csrfToken in window.__APP_CONFIG__
// with the discovered upstream token so the web bundle can initialize RPCs,
// WebSocket frames, and artifact URLs identically to headless serve mode.
func injectAppConfigCSRFToken(html []byte, token string) []byte {
	if token == "" || !bytes.Contains(html, []byte("__APP_CONFIG__")) {
		return html
	}
	loc := emptyAppConfigCSRFRe.FindIndex(html)
	if loc == nil {
		return html
	}
	encoded, err := json.Marshal(token)
	if err != nil {
		return html
	}
	var out bytes.Buffer
	out.Grow(len(html) + len(encoded))
	out.Write(html[:loc[0]])
	out.WriteString(`"csrfToken":`)
	out.Write(encoded)
	out.Write(html[loc[1]:])
	return out.Bytes()
}

// injectWebPushClientScript inserts the Web Push client loader before </head>
// so iOS/Android PWAs register /sw.js and expose push settings in Appearance.
func injectWebPushClientScript(html []byte) []byte {
	if bytes.Contains(html, []byte(`id="agy-webpush-client"`)) {
		return html
	}
	idx := bytes.Index(html, []byte("</head>"))
	if idx < 0 {
		return html
	}
	tag := `<script id="agy-webpush-client" src="` + webpush.ClientScriptURL + `"></script>`
	var out bytes.Buffer
	out.Grow(len(html) + len(tag))
	out.Write(html[:idx])
	out.WriteString(tag)
	out.Write(html[idx:])
	return out.Bytes()
}

// injectPowertoolsClientScript inserts the lightweight mobile powertools script
// (Chinese i18n, compact layout, quota pill, multi-account quota & switcher)
// before </head>.
func injectPowertoolsClientScript(html []byte) []byte {
	if bytes.Contains(html, []byte(`id="agy-powertools-client"`)) {
		return html
	}
	idx := bytes.Index(html, []byte("</head>"))
	if idx < 0 {
		return html
	}
	tag := `<script id="agy-powertools-client" src="` + powertools.ClientScriptURL + `"></script>`
	var out bytes.Buffer
	out.Grow(len(html) + len(tag))
	out.Write(html[:idx])
	out.WriteString(tag)
	out.Write(html[idx:])
	return out.Bytes()
}

// prewarmTimeout bounds the startup fetch so a language server that accepts the
// connection but never answers cannot hold the goroutine forever.
const prewarmTimeout = 30 * time.Second

// Prewarm fetches and patches the bundle once so the first browser to ask is
// served from memory. Without it that visitor waits for the language server to
// hand over the roughly 9 MB bundle and for the regexp patches to run over it,
// which takes several seconds on top of the download itself.
func (p *Proxy) Prewarm() error {
	return p.PrewarmContext(context.Background())
}

// PrewarmContext is Prewarm bounded by the caller's lifecycle context.
func (p *Proxy) PrewarmContext(parent context.Context) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, prewarmTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.target.String()+"/main.js", nil)
	if err != nil {
		return err
	}
	if p.opts.TargetCSRFToken != "" {
		req.Header.Set("x-codeium-csrf-token", p.opts.TargetCSRFToken)
	}

	resp, err := p.transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("language server answered %s for /main.js", resp.Status)
	}
	return p.modifyResponse(resp)
}

// Close releases idle upstream transport connections and active sidecar sockets
// when a proxy instance is retired.
func (p *Proxy) Close() {
	if p == nil {
		return
	}
	p.closeOnce.Do(func() {
		if p.closed != nil {
			close(p.closed)
		}
	})
	if p.transport != nil {
		p.transport.CloseIdleConnections()
	}
	if p.sidecarTransport != nil {
		p.sidecarTransport.CloseIdleConnections()
	}
}

// transportPatchMissing reports whether the WebSocket transport patch was
// enabled but did not match, so the bundle keeps using fetch streaming.
func transportPatchMissing(report patches.Report) bool {
	for _, res := range report {
		if res.ID == "websocket-transport-default" {
			return res.Status == patches.StatusMissing
		}
	}
	return false
}

// redirectStaleBundle answers a bundle URL from an earlier deploy with a redirect
// to the current one. The HTML only ever names the current key, so an old key comes
// from the browser replaying what it loaded last time. iPhones do this alongside the
// real request after a deploy, and sending the whole bundle to both means two
// multi-megabyte downloads while the page is still blank. The key also changes when
// only the HTML patches do, so a copy whose tag still matches gets its 304 instead,
// rather than a redirect to a URL the browser has nothing cached for.
func (p *Proxy) redirectStaleBundle(w http.ResponseWriter, r *http.Request) bool {
	current := p.opts.Patch.CacheKey
	requested := r.URL.Query().Get("agy")
	if current == "" || requested == "" || requested == current {
		return false
	}
	if _, _, tag := p.cachedBundle(); etagMatches(r.Header.Get("If-None-Match"), tag) {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/main.js?agy="+current, http.StatusFound)
	return true
}

func (p *Proxy) cachedBundle() ([]byte, []byte, string) {
	p.mainJSMu.RLock()
	defer p.mainJSMu.RUnlock()
	return p.cachedMainJS, p.cachedMainJSGzip, p.cachedMainTag
}

func (p *Proxy) cachedRootHTML() []byte {
	p.htmlMu.RLock()
	defer p.htmlMu.RUnlock()
	if p.cachedHTML == nil || p.cachedHTMLMissingWS != p.wsTransportMissing.Load() {
		return nil
	}
	return p.cachedHTML
}

// BundleSnapshot returns the currently cached patched bundle metadata without
// issuing any upstream requests.
func (p *Proxy) BundleSnapshot() BundleSnapshot {
	p.mainJSMu.RLock()
	mainReady := p.cachedMainJS != nil
	mainTag := p.cachedMainTag
	p.mainJSMu.RUnlock()

	p.htmlMu.RLock()
	htmlHash := ""
	if p.cachedHTML != nil && p.cachedHTMLMissingWS == p.wsTransportMissing.Load() {
		htmlHash = p.cachedHTMLHash
	}
	p.htmlMu.RUnlock()

	return BundleSnapshot{
		CacheKey:    p.opts.Patch.CacheKey,
		MainJSETag:  mainTag,
		MainJSReady: mainReady,
		HTMLHash:    htmlHash,
		CSRFToken:   p.opts.TargetCSRFToken,
	}
}

// EnsureBundleSnapshot returns the cached bundle metadata, fetching and patching
// /main.js and/or / from the upstream language server on demand if missing.
func (p *Proxy) EnsureBundleSnapshot(parent context.Context) BundleSnapshot {
	snap := p.BundleSnapshot()
	if snap.MainJSReady && snap.HTMLHash != "" {
		return snap
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()

	if !snap.MainJSReady {
		_ = p.fetchAndPatchPath(ctx, "/main.js", "")
	}
	if snap.HTMLHash == "" {
		_ = p.fetchAndPatchPath(ctx, "/", "text/html")
	}
	return p.BundleSnapshot()
}

func (p *Proxy) fetchAndPatchPath(ctx context.Context, path, accept string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.target.String()+path, nil)
	if err != nil {
		return err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if p.opts.TargetCSRFToken != "" {
		req.Header.Set("x-codeium-csrf-token", p.opts.TargetCSRFToken)
	}
	resp, err := p.transport.RoundTrip(req)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return fmt.Errorf("language server answered %s for %s", resp.Status, path)
	}
	return p.modifyResponse(resp)
}

// staticAssetCacheControl lets browsers reuse unpatched static assets (render-
// blocking CSS, syntax highlighters, icons, fonts) from disk cache for 1 hour
// and revalidate in the background for a day, avoiding per-navigation round
// trips caused by the language server's default "no-cache" header.
const staticAssetCacheControl = "private, max-age=3600, stale-while-revalidate=86400"

func isCacheableStaticAsset(path string) bool {
	if path == "/main.js" || strings.HasPrefix(path, "/__agy/") {
		return false
	}
	for _, ext := range []string{".css", ".js", ".svg", ".png", ".ico", ".woff2", ".woff", ".ttf", ".mp3", ".wasm"} {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

// bundleCacheControl makes browsers revalidate the patched bundle on every
// load. A matching ETag costs a 304 instead of the multi-megabyte body. Because
// the tag is derived from the patched bytes, when language_server updates or
// patches change, browsers pick up the new bundle on revalidation.
// private keeps shared caches and CDNs from storing a bundle that is only
// served behind authentication and embeds workspace paths.
const bundleCacheControl = "private, no-cache"

func bundleETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func setBundleValidators(h http.Header, tag string) {
	h.Set("Cache-Control", bundleCacheControl)
	h.Set("ETag", tag)
	h.Del("Last-Modified")
}

// etagMatches compares If-None-Match against the bundle tag. Weak tags are
// accepted because compressing proxies such as nginx and Cloudflare weaken
// the ETag they pass on.
func etagMatches(header, tag string) bool {
	if header == "" || tag == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if part == "*" || part == tag {
			return true
		}
	}
	return false
}

// isWebSocketUpgrade reports whether r asks to switch to WebSocket. Upgrade is
// a token list and may repeat, so a request naming websocket among other
// protocols counts too and gets the WebSocket checks.
func isWebSocketUpgrade(r *http.Request) bool {
	return headerContainsToken(r.Header, "Upgrade", "websocket")
}

// settleProtocolSwitch leaves a WebSocket upgrade asking for websocket alone
// and strips any other protocol switch from the request. ReverseProxy passes on
// an Upgrade that Connection lists and hands the socket over on a 101, which
// would let a request that is not classed as WebSocket skip the origin checks
// and the connection tracking that WebSocket requests get.
func settleProtocolSwitch(r *http.Request) {
	if isWebSocketUpgrade(r) {
		r.Header.Set("Upgrade", "websocket")
		return
	}
	dropProtocolSwitch(r.Header)
}

// dropProtocolSwitch removes Upgrade and the upgrade token from Connection,
// keeping any other headers Connection names.
func dropProtocolSwitch(h http.Header) {
	h.Del("Upgrade")
	lines := h.Values("Connection")
	if len(lines) == 0 {
		return
	}
	var kept []string
	for _, line := range lines {
		for _, tok := range strings.Split(line, ",") {
			tok = strings.TrimSpace(tok)
			if tok != "" && !strings.EqualFold(tok, "upgrade") {
				kept = append(kept, tok)
			}
		}
	}
	h.Del("Connection")
	if len(kept) > 0 {
		h.Set("Connection", strings.Join(kept, ", "))
	}
}

func (p *Proxy) sameOriginRequest(r *http.Request) bool {
	ok, unverified := auth.CheckSameOrigin(r, p.opts.TrustedProxies, p.opts.PublicURL)
	if ok && unverified {
		auth.WarnUnverifiedOriginFallback()
	}
	return ok
}

// sameOriginUpgrade rejects cross-origin WebSocket handshakes. The Director
// rewrites Origin to the loopback target, which disables the language
// server's own Origin check, and browsers apply no CORS to WebSockets, so a
// page on another subdomain or another port of the same host could otherwise
// open an authenticated RPC socket with the session cookie.
//
// When the reverse proxy forwards neither Host nor X-Forwarded-Host, only
// loopback names are left to compare against; the check is skipped with a
// warning only when Sec-Fetch-Site does not contradict same-origin.
func (p *Proxy) sameOriginUpgrade(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		log.Printf("[proxy] rejected WebSocket upgrade with missing Origin header: Sec-Fetch-Site=%q Host=%q X-Forwarded-Host=%q", r.Header.Get("Sec-Fetch-Site"), r.Host, r.Header.Get("X-Forwarded-Host"))
		return false
	}
	ok, unverified := auth.CheckSameOrigin(r, p.opts.TrustedProxies, p.opts.PublicURL)
	if ok {
		if unverified {
			log.Printf("[proxy] warning: WebSocket upgrade from Origin %q accepted without Host verification (reverse proxy forwarded no external Host header)", origin)
		}
		return true
	}
	log.Printf("[proxy] rejected cross-origin WebSocket upgrade: Origin=%q Sec-Fetch-Site=%q Host=%q X-Forwarded-Host=%q. Ensure your reverse proxy forwards Host (e.g. proxy_set_header Host $host;)", origin, r.Header.Get("Sec-Fetch-Site"), r.Host, r.Header.Get("X-Forwarded-Host"))
	return false
}

func (p *Proxy) trustedForwardedHost(r *http.Request) string {
	return auth.TrustedForwardedHost(r, p.opts.TrustedProxies)
}

func (p *Proxy) report(target patches.Target, report patches.Report) {
	if p.opts.OnReport == nil {
		return
	}
	if _, loaded := p.reported.LoadOrStore(target, true); loaded {
		return
	}
	p.opts.OnReport(target, report)
}

func errorHandler(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		return
	}
	msg := err.Error()
	if strings.Contains(msg, "context canceled") || strings.Contains(msg, "client disconnected") {
		return
	}

	if r.Header.Get("x-grpc-web") != "" || strings.Contains(r.Header.Get("Content-Type"), "application/grpc-web") {
		w.Header().Set("Content-Type", "application/grpc-web+json")
		w.Header().Set("grpc-status", "14") // Unavailable
		w.Header().Set("grpc-message", "Antigravity language server is restarting")
		w.WriteHeader(http.StatusOK)
		return
	}

	w.WriteHeader(http.StatusBadGateway)
	_, _ = w.Write([]byte("Antigravity is not reachable. Is the language server still running?"))
}
