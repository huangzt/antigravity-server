package com.antigravity.mobile.web

import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import android.webkit.WebView
import androidx.webkit.ScriptHandler
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import org.json.JSONObject

/**
 * 网页 ↔ 原生桥。网页看到的是 window.__agyNativeApp（与 iOS WebViewContainer.swift 注入的对象同名同方法），
 * 由 SHIM_JS 在 document-start 时定义，内部调用 addJavascriptInterface 注入的 window.__agyNativeAndroid。
 *
 * 网页侧方法（internal/powertools/files/client.js 在用）：
 *   isNative, platform("android"), copyText(text), openSettings(), sendTestPush(),
 *   setPushEnabled(enabled), switchRoute(origin), getState(), _updateState(patch)
 * 状态字段沿用 iOS 名字 apnsEnabled / apnsReady / apnsHint（client.js 读这几个 key），Android 上表示 FCM 状态。
 *
 * 安全约束：
 * - 只对受信服务器 origin 白名单开放桥接：
 *   1. 支持 DOCUMENT_START_SCRIPT 时仅向 allowedOrigins 注册 document-start 脚本（配置变化时动态更新）；
 *   2. 兜底注入 injectShimIfNeeded 与状态推送 pushState 均先校验当前页面 origin 是否在白名单内；
 *   3. 所有 @JavascriptInterface 切回主线程后再次校验当前页面 origin，不受信页面调用直接忽略。
 */
class NativeBridge(
    private val callbacks: Callbacks,
    private val allowedOriginsProvider: () -> Set<String> = { emptySet() },
    private val currentUrlProvider: () -> String? = { null },
) {

    interface Callbacks {
        fun onCopyText(text: String)
        fun onOpenSettings()
        fun onSendTestPush()
        fun onSetPushEnabled(enabled: Boolean)
        fun onSwitchRoute(origin: String)
    }

    data class State(
        val apnsEnabled: Boolean = true,
        val apnsReady: Boolean = false,
        val apnsHint: String = "",
        val activeOrigin: String = "",
        val activeKind: String = "",
        val activeLatencyMs: Int? = null,
        val offlineVersion: String = "",
    ) {
        fun toJson(): String = JSONObject()
            .put("apnsEnabled", apnsEnabled)
            .put("apnsReady", apnsReady)
            .put("apnsHint", apnsHint)
            .put("activeOrigin", activeOrigin)
            .put("activeKind", activeKind)
            .put("activeLatencyMs", activeLatencyMs ?: JSONObject.NULL)
            .put("offlineVersion", offlineVersion)
            .toString()
    }

    private val main = Handler(Looper.getMainLooper())
    private var documentStartSupported = false
    private var documentStartHandler: ScriptHandler? = null
    private var registeredRules: Set<String> = emptySet()
    private var lastState: State = State()

    private inline fun runIfTrusted(crossinline action: () -> Unit) {
        main.post {
            val allowed = allowedOriginsProvider()
            val curUrl = currentUrlProvider()
            if (WebPolicy.isTrustedOrigin(curUrl, allowed)) {
                action()
            }
        }
    }

    @JavascriptInterface
    fun copyText(text: String?) = runIfTrusted {
        callbacks.onCopyText(text.orEmpty())
    }

    @JavascriptInterface
    fun openSettings() = runIfTrusted {
        callbacks.onOpenSettings()
    }

    @JavascriptInterface
    fun sendTestPush() = runIfTrusted {
        callbacks.onSendTestPush()
    }

    @JavascriptInterface
    fun setPushEnabled(enabled: Boolean) = runIfTrusted {
        callbacks.onSetPushEnabled(enabled)
    }

    @JavascriptInterface
    fun switchRoute(origin: String?) = runIfTrusted {
        callbacks.onSwitchRoute(origin.orEmpty())
    }

    /** 注入 JS 接口与受限 origin 的 document-start shim。必须在第一次 loadUrl 之前调用。 */
    fun install(webView: WebView, allowedOrigins: Set<String> = allowedOriginsProvider()) {
        webView.addJavascriptInterface(this, JS_INTERFACE_NAME)
        documentStartSupported = WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)
        updateAllowedOrigins(webView, allowedOrigins)
    }

    /** 当配置的公网/局域网 origin 列表变化时，动态更新 document-start 注入白名单。 */
    fun updateAllowedOrigins(webView: WebView, allowedOrigins: Set<String>) {
        val normalized = WebPolicy.normalizeAllowedOrigins(allowedOrigins)
        if (!documentStartSupported) return
        if (normalized == registeredRules && (documentStartHandler != null || normalized.isEmpty())) return

        try {
            documentStartHandler?.remove()
        } catch (_: Throwable) {
        }
        documentStartHandler = null
        registeredRules = normalized

        if (normalized.isNotEmpty()) {
            documentStartHandler = WebViewCompat.addDocumentStartJavaScript(webView, SHIM_JS, normalized)
        }
    }

    /** 老 WebView 不支持 document-start 注入时，由 WebShell 在 onPageStarted 针对受信 origin 兜底注入。 */
    fun injectShimIfNeeded(webView: WebView, url: String? = webView.url) {
        if (!WebPolicy.isTrustedOrigin(url, allowedOriginsProvider())) return
        if (!documentStartSupported) {
            webView.evaluateJavascript(SHIM_JS, null)
        }
        pushState(webView, lastState, url)
    }

    /** 把原生状态推给受信网页（触发 agy-native-state-change 事件）。对照 iOS syncNativeBridgeState。 */
    fun pushState(webView: WebView, state: State, url: String? = webView.url) {
        lastState = state
        if (!WebPolicy.isTrustedOrigin(url, allowedOriginsProvider())) return
        webView.evaluateJavascript(
            "window.$JS_OBJECT_NAME && window.$JS_OBJECT_NAME._updateState(${state.toJson()});",
            null,
        )
    }

    fun detach() {
        try {
            documentStartHandler?.remove()
        } catch (_: Throwable) {
        }
        documentStartHandler = null
        registeredRules = emptySet()
    }

    companion object {
        const val JS_OBJECT_NAME = "__agyNativeApp"
        const val JS_INTERFACE_NAME = "__agyNativeAndroid"
        const val STATE_CHANGE_EVENT = "agy-native-state-change"
        const val PLATFORM = "android"

        val SHIM_JS = """
            (function () {
              if (window.__agyNativeApp && window.__agyNativeApp.isNative) return;
              var n = window.__agyNativeAndroid;
              if (!n) return;
              var _state = { apnsEnabled: true, apnsReady: false, apnsHint: "", activeOrigin: "", activeKind: "", activeLatencyMs: null, offlineVersion: "" };
              function call(fn) { try { fn(); } catch (e) {} }
              window.__agyNativeApp = {
                isNative: true,
                platform: "android",
                copyText: function (text) { call(function () { n.copyText(String(text == null ? "" : text)); }); },
                openSettings: function () { call(function () { n.openSettings(); }); },
                sendTestPush: function () { call(function () { n.sendTestPush(); }); },
                setPushEnabled: function (enabled) { call(function () { n.setPushEnabled(Boolean(enabled)); }); },
                switchRoute: function (origin) { call(function () { n.switchRoute(String(origin || "")); }); },
                getState: function () { return Object.assign({}, _state); },
                _updateState: function (patch) {
                  if (patch && typeof patch === "object") {
                    _state = Object.assign({}, _state, patch);
                    try { window.dispatchEvent(new CustomEvent("agy-native-state-change", { detail: _state })); } catch (e) {}
                  }
                }
              };
            })();
        """.trimIndent()
    }
}
