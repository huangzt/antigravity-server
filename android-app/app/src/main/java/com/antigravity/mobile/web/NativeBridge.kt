package com.antigravity.mobile.web

import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import android.webkit.WebView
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
 * @JavascriptInterface 方法在 JavaBridge 线程被调用，这里统一转到主线程再回调 [Callbacks]。
 * TODO(webshell): 只允许受信 origin（config.allOrigins）调用；可考虑改用 WebViewCompat.addWebMessageListener + allowedOriginRules。
 */
class NativeBridge(private val callbacks: Callbacks) {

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
    ) {
        fun toJson(): String = JSONObject()
            .put("apnsEnabled", apnsEnabled)
            .put("apnsReady", apnsReady)
            .put("apnsHint", apnsHint)
            .toString()
    }

    private val main = Handler(Looper.getMainLooper())
    private var documentStartInstalled = false

    @JavascriptInterface
    fun copyText(text: String?) {
        main.post { callbacks.onCopyText(text.orEmpty()) }
    }

    @JavascriptInterface
    fun openSettings() {
        main.post { callbacks.onOpenSettings() }
    }

    @JavascriptInterface
    fun sendTestPush() {
        main.post { callbacks.onSendTestPush() }
    }

    @JavascriptInterface
    fun setPushEnabled(enabled: Boolean) {
        main.post { callbacks.onSetPushEnabled(enabled) }
    }

    @JavascriptInterface
    fun switchRoute(origin: String?) {
        main.post { callbacks.onSwitchRoute(origin.orEmpty()) }
    }

    /** 注入 JS 接口与 shim。必须在第一次 loadUrl 之前调用。 */
    fun install(webView: WebView) {
        webView.addJavascriptInterface(this, JS_INTERFACE_NAME)
        if (WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            WebViewCompat.addDocumentStartJavaScript(webView, SHIM_JS, setOf("*"))
            documentStartInstalled = true
        }
    }

    /** 老 WebView 不支持 document-start 注入时，由 WebShell 在 onPageStarted 兜底注入。 */
    fun injectShimIfNeeded(webView: WebView) {
        if (!documentStartInstalled) webView.evaluateJavascript(SHIM_JS, null)
    }

    /** 把原生状态推给网页（触发 agy-native-state-change 事件）。对照 iOS syncNativeBridgeState。 */
    fun pushState(webView: WebView, state: State) {
        webView.evaluateJavascript(
            "window.$JS_OBJECT_NAME && window.$JS_OBJECT_NAME._updateState(${state.toJson()});",
            null,
        )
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
              var _state = { apnsEnabled: true, apnsReady: false, apnsHint: "" };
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
