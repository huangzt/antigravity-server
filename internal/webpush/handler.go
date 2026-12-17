package webpush

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/AFSlayer/antigravity-server/internal/auth"
)

const (
	// ServiceWorkerPath is registered at root scope so iOS/Android PWAs can
	// receive Web Push events for the whole origin.
	ServiceWorkerPath = "/sw.js"
	PagePath          = "/__agy/push"
	ClientScriptPath  = "/__agy/push/client.js"
	ConfigAPIPath     = "/__agy/api/push/config"
	SubscribeAPIPath  = "/__agy/api/push/subscribe"
	UnsubscribePath   = "/__agy/api/push/unsubscribe"
	TestAPIPath       = "/__agy/api/push/test"
)

//go:embed files/sw.js
var swScript string

//go:embed files/client.js
var clientScript string

//go:embed files/push.html
var pushPageHTML string

var clientVersion = func() string {
	sum := sha256.Sum256([]byte(clientScript))
	return hex.EncodeToString(sum[:6])
}()

// ClientScriptURL includes a content hash so browsers refresh the client UI
// immediately after an upgrade.
var ClientScriptURL = ClientScriptPath + "?v=" + clientVersion

// IsPublicPath reports whether path must be served without session cookies.
// Only /sw.js is public so iOS/Chrome background Service Worker update checks
// never fail with a redirect to login.
func IsPublicPath(path string) bool {
	return path == ServiceWorkerPath
}

// Handler serves the Service Worker, push settings UI, and subscription APIs.
type Handler struct {
	vapid     *VAPIDKeys
	store     *Store
	sender    *Sender
	trusted   []*net.IPNet
	publicURL string
}

// NewHandler creates the HTTP handler for Web Push.
func NewHandler(vapid *VAPIDKeys, store *Store, sender *Sender) *Handler {
	return &Handler{
		vapid:  vapid,
		store:  store,
		sender: sender,
	}
}

// WithSameOrigin enables Origin/Host enforcement on state-changing API routes.
func (h *Handler) WithSameOrigin(trusted []*net.IPNet, publicURL string) *Handler {
	h.trusted = trusted
	h.publicURL = publicURL
	return h
}

// Register mounts all Web Push routes onto mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc(ServiceWorkerPath, h.handleSW)
	mux.HandleFunc(PagePath, h.handlePage)
	mux.HandleFunc(ClientScriptPath, h.handleClientScript)
	mux.HandleFunc(ConfigAPIPath, h.handleConfig)
	mux.HandleFunc(SubscribeAPIPath, h.handleSubscribe)
	mux.HandleFunc(UnsubscribePath, h.handleUnsubscribe)
	mux.HandleFunc(TestAPIPath, h.handleTest)
	mux.HandleFunc(APNSRegisterPath, h.handleAPNSRegister)
	mux.HandleFunc(APNSUnregisterPath, h.handleAPNSUnregister)
	mux.HandleFunc(APNSTestPath, h.handleAPNSTest)
	mux.HandleFunc(FCMRegisterPath, h.handleFCMRegister)
	mux.HandleFunc(FCMUnregisterPath, h.handleFCMUnregister)
	mux.HandleFunc(FCMTestPath, h.handleFCMTest)
	mux.HandleFunc(APNSLiveActivityRegisterPath, h.handleLiveActivityRegister)
	mux.HandleFunc(APNSLiveActivityUnregisterPath, h.handleLiveActivityUnregister)
	mux.HandleFunc(APNSLiveActivityTestPath, h.handleLiveActivityTest)
	mux.HandleFunc(APNSLiveActivityActivePath, h.handleLiveActivityActive)
}

func (h *Handler) handleSW(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, swScript)
	}
}

func (h *Handler) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, pushPageHTML)
	}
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
		_, _ = io.WriteString(w, clientScript)
	}
}

func (h *Handler) checkSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if ok, _ := auth.CheckSameOrigin(r, h.trusted, h.publicURL); ok {
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]any{"error": "请求来源校验未通过"})
	return false
}

func (h *Handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	apnsConfigured := false
	apnsDevices := 0
	liveActivityDevices := 0
	if h.sender != nil && h.sender.APNS() != nil {
		apnsConfigured = h.sender.APNS().Configured()
		if st := h.sender.APNS().Store(); st != nil {
			apnsDevices = st.Count()
		}
	}
	if h.sender != nil && h.sender.LiveActivity() != nil && h.sender.LiveActivity().Store() != nil {
		liveActivityDevices = h.sender.LiveActivity().Store().ActiveTargetCount()
	}
	fcmConfigured := false
	fcmDevices := 0
	if h.sender != nil && h.sender.FCM() != nil {
		fcmConfigured = h.sender.FCM().Configured()
		if st := h.sender.FCM().Store(); st != nil {
			fcmDevices = st.Count()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"publicKey":               h.vapid.PublicKey,
		"subscribedCount":         h.store.Count(),
		"apnsConfigured":          apnsConfigured,
		"apnsDeviceCount":         apnsDevices,
		"liveActivityDeviceCount": liveActivityDevices,
		"fcmConfigured":           fcmConfigured,
		"fcmDeviceCount":          fcmDevices,
		"enabled":                 true,
	})
}

func (h *Handler) handleSubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8192))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "无法读取订阅信息"})
		return
	}
	var req struct {
		Endpoint string           `json:"endpoint"`
		Keys     SubscriptionKeys `json:"keys"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "订阅数据格式不正确"})
		return
	}
	sub := Subscription{
		Endpoint:  strings.TrimSpace(req.Endpoint),
		Keys:      req.Keys,
		Label:     labelFromUserAgent(r.UserAgent()),
		CreatedAt: time.Now().UTC(),
	}
	if err := h.store.Add(sub); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"subscribedCount": h.store.Count(),
	})
}

func (h *Handler) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式不正确"})
		return
	}
	if err := h.store.Remove(req.Endpoint); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "保存设置失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"subscribedCount": h.store.Count(),
	})
}

func (h *Handler) handleTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		Endpoint string `json:"endpoint"`
		URL      string `json:"url"`
	}
	_ = json.Unmarshal(body, &req)

	targetURL := "/"
	if u := strings.TrimSpace(req.URL); strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") && !strings.HasPrefix(u, "/__agy/") {
		targetURL = u
	}

	note := Notification{
		Title: "Antigravity 推送测试成功",
		Body:  "点击通知可直接回到对应对话。",
		URL:   targetURL,
		Tag:   "agy-test",
	}

	if ep := strings.TrimSpace(req.Endpoint); ep != "" {
		if err := h.sender.SendToEndpoint(r.Context(), ep, note); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
		return
	}

	sent, err := h.sender.Broadcast(r.Context(), note)
	if sent == 0 {
		msg := "没有已开启推送的设备"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": sent})
}

func (h *Handler) handleAPNSRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	if isAndroidPlatform(body) {
		h.registerFCM(w, r, body)
		return
	}
	apns := h.sender.APNS()
	if apns == nil || apns.Store() == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "服务端未初始化 APNs 存储"})
		return
	}
	var req struct {
		Token   string `json:"token"`
		Sandbox bool   `json:"sandbox"`
		Label   string `json:"label"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "参数格式不正确"})
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = "iOS App"
	}
	if err := apns.Store().Upsert(APNSDevice{
		Token:   req.Token,
		Sandbox: req.Sandbox,
		Label:   label,
	}); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"apnsConfigured": apns.Configured(),
		"deviceCount":    apns.Store().Count(),
	})
}

func (h *Handler) handleAPNSUnregister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	if isAndroidPlatform(body) {
		h.unregisterFCM(w, body)
		return
	}
	apns := h.sender.APNS()
	if apns == nil || apns.Store() == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(body, &req)
	_ = apns.Store().Remove(req.Token)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"deviceCount": apns.Store().Count(),
	})
}

func (h *Handler) handleAPNSTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	if isAndroidPlatform(body) {
		h.testFCM(w, r, body)
		return
	}
	apns := h.sender.APNS()
	if apns == nil || !apns.Configured() {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "服务端尚未配置 APNs .p8 推送密钥（请配置 ~/.agy-remote/apns.json）"})
		return
	}
	var req struct {
		Token string `json:"token"`
		URL   string `json:"url"`
	}
	_ = json.Unmarshal(body, &req)
	targetURL := "/"
	if u := strings.TrimSpace(req.URL); strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") && !strings.HasPrefix(u, "/__agy/") {
		targetURL = u
	}
	note := Notification{
		Title: "Antigravity 原生推送测试成功",
		Body:  "点击通知可直接回到对应对话。",
		URL:   targetURL,
		Tag:   "agy-apns-test",
	}
	if tok := strings.TrimSpace(req.Token); tok != "" {
		if err := apns.SendToToken(r.Context(), tok, note); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
		return
	}
	sent, err := apns.Broadcast(r.Context(), note)
	if sent == 0 {
		msg := "没有已注册的 iOS 原生设备"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": sent})
}

// isAndroidPlatform reports whether a native registration body targets
// Android ("platform":"android"), so the APNs routes can delegate to FCM.
func isAndroidPlatform(body []byte) bool {
	var req struct {
		Platform string `json:"platform"`
	}
	_ = json.Unmarshal(body, &req)
	return strings.EqualFold(strings.TrimSpace(req.Platform), "android")
}

func (h *Handler) fcmOrError(w http.ResponseWriter) *FCMSender {
	if h.sender == nil || h.sender.FCM() == nil || h.sender.FCM().Store() == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "服务端未初始化 FCM 存储"})
		return nil
	}
	return h.sender.FCM()
}

func (h *Handler) handleFCMRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8192))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	h.registerFCM(w, r, body)
}

func (h *Handler) registerFCM(w http.ResponseWriter, r *http.Request, body []byte) {
	fcm := h.fcmOrError(w)
	if fcm == nil {
		return
	}
	var req struct {
		Token    string `json:"token"`
		Label    string `json:"label"`
		Platform string `json:"platform"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "参数格式不正确"})
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = "Android App"
	}
	if runes := []rune(label); len(runes) > 64 {
		label = string(runes[:64])
	}
	if err := fcm.Store().Upsert(FCMDevice{
		Token:    req.Token,
		Platform: "android",
		Label:    label,
	}); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"fcmConfigured": fcm.Configured(),
		"deviceCount":   fcm.Store().Count(),
	})
}

func (h *Handler) handleFCMUnregister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
	h.unregisterFCM(w, body)
}

func (h *Handler) unregisterFCM(w http.ResponseWriter, body []byte) {
	if h.sender == nil || h.sender.FCM() == nil || h.sender.FCM().Store() == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	store := h.sender.FCM().Store()
	var req struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(body, &req)
	_ = store.Remove(req.Token)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"deviceCount": store.Count(),
	})
}

func (h *Handler) handleFCMTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
	h.testFCM(w, r, body)
}

func (h *Handler) testFCM(w http.ResponseWriter, r *http.Request, body []byte) {
	var fcm *FCMSender
	if h.sender != nil {
		fcm = h.sender.FCM()
	}
	if fcm == nil || !fcm.Configured() {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "服务端尚未配置 FCM 服务账号（请配置 ~/.agy-remote/fcm.json）"})
		return
	}
	var req struct {
		Token string `json:"token"`
		URL   string `json:"url"`
	}
	_ = json.Unmarshal(body, &req)
	targetURL := "/"
	if u := strings.TrimSpace(req.URL); strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") && !strings.HasPrefix(u, "/__agy/") {
		targetURL = u
	}
	note := Notification{
		Title:     "Antigravity 安卓推送测试成功",
		Body:      "点击通知可直接回到对应对话。",
		URL:       targetURL,
		CascadeID: conversationIDFromURL(targetURL),
		Tag:       "agy-fcm-test",
	}
	if tok := strings.TrimSpace(req.Token); tok != "" {
		if err := fcm.SendToToken(r.Context(), tok, note); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": 1})
		return
	}
	sent, err := fcm.Broadcast(r.Context(), note)
	if sent == 0 {
		msg := "没有已注册的安卓原生设备"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": sent})
}

func (h *Handler) handleLiveActivityRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	la := h.sender.LiveActivity()
	if la == nil || la.Store() == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "服务端未启用灵动岛推送"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求无效"})
		return
	}
	var req struct {
		DeviceID         string `json:"deviceId"`
		PushToStartToken string `json:"pushToStartToken"`
		CascadeID        string `json:"cascadeId"`
		ActivityToken    string `json:"activityToken"`
		Sandbox          bool   `json:"sandbox"`
		Label            string `json:"label"`
		Enabled          *bool  `json:"enabled"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "参数格式不正确"})
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = "iOS App"
	}

	if strings.TrimSpace(req.CascadeID) != "" && strings.TrimSpace(req.ActivityToken) != "" {
		if err := la.Store().UpsertActivityToken(req.DeviceID, req.CascadeID, req.ActivityToken, req.Sandbox, label); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		devID := req.DeviceID
		cid := strings.TrimSpace(req.CascadeID)
		go func() {
			recCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			la.OnActivityTokenRegistered(recCtx, devID, cid)
		}()
	} else {
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		if err := la.Store().UpsertPushToStart(req.DeviceID, req.PushToStartToken, req.Sandbox, label, enabled); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}

	apnsConfigured := h.sender.APNS() != nil && h.sender.APNS().Configured()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"apnsConfigured": apnsConfigured,
		"deviceCount":    la.Store().ActiveTargetCount(),
	})
}

func (h *Handler) handleLiveActivityUnregister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	la := h.sender.LiveActivity()
	if la == nil || la.Store() == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		DeviceID   string `json:"deviceId"`
		CascadeID  string `json:"cascadeId"`
		DisableAll bool   `json:"disableAll"`
	}
	_ = json.Unmarshal(body, &req)
	if req.DisableAll {
		_ = la.Store().DisableDevice(req.DeviceID)
	} else if strings.TrimSpace(req.CascadeID) != "" {
		_ = la.Store().RemoveActivityToken(req.DeviceID, req.CascadeID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"deviceCount": la.Store().ActiveTargetCount(),
	})
}

func (h *Handler) handleLiveActivityTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	if !h.checkSameOrigin(w, r) {
		return
	}
	la := h.sender.LiveActivity()
	if la == nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "服务端尚未启用灵动岛推送"})
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		DeviceID string `json:"deviceId"`
	}
	_ = json.Unmarshal(body, &req)
	sent, err := la.SendTest(r.Context(), req.DeviceID)
	if err != nil || sent == 0 {
		msg := "发送失败"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": sent})
}

func (h *Handler) handleLiveActivityActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "Method not allowed"})
		return
	}
	la := h.sender.LiveActivity()
	if la == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "activities": []any{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"activities": la.ActiveSnapshots(),
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
