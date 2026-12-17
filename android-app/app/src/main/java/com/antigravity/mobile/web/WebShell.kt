package com.antigravity.mobile.web

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Bitmap
import android.net.Uri
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient

/**
 * 全屏 WebView 的封装，对照 iOS WebViewContainer.swift 的 WebViewControllerBridge + WebViewContainer。
 * 只放最小实现：能全屏加载 URL、回调页面事件。业务（SPA 原地跳转、上传、相机、外链、安全区）是 TODO(webshell)。
 */
@SuppressLint("SetJavaScriptEnabled")
class WebShell(context: Context, private val listener: Listener) {

    interface Listener {
        fun onPageStarted(url: String) {}
        fun onPageLoaded(url: String)
        fun onPageLoadFailed(url: String?, description: String?)
        /** 含 SPA history 变化。 */
        fun onUrlChanged(url: String) {}
        /** 渲染进程崩溃，WebView 已不可用，宿主应重建。 */
        fun onRenderProcessGone() {}
    }

    private var bridge: NativeBridge? = null

    val webView: WebView = WebView(context).apply {
        layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        settings.javaScriptEnabled = true
        settings.domStorageEnabled = true
        settings.mediaPlaybackRequiresUserGesture = false
        settings.cacheMode = WebSettings.LOAD_DEFAULT
        webViewClient = Client()
        webChromeClient = WebChromeClient() // TODO(webshell): 文件选择、相机/麦克风权限、全屏视频
        CookieManager.getInstance().setAcceptCookie(true)
    }

    fun installBridge(bridge: NativeBridge) {
        this.bridge = bridge
        bridge.install(webView)
    }

    fun load(url: String) = webView.loadUrl(url)

    /** 对照 iOS navigateInPlace：同源时用 SPA 路由原地跳转，否则整页加载。 */
    fun navigateInPlace(path: String, fallbackOrigin: String) {
        // TODO(webshell): 同源 history.pushState + popstate
        load(fallbackOrigin + path)
    }

    fun goBack(): Boolean {
        if (!webView.canGoBack()) return false
        webView.goBack()
        return true
    }

    fun reload() = webView.reload()

    fun currentUrl(): String? = webView.url

    /** 当前页面的站内路径（含 query），无页面时为 "/"。 */
    fun currentPath(): String {
        val uri = webView.url?.let(Uri::parse) ?: return "/"
        val path = uri.encodedPath?.takeIf { it.isNotEmpty() } ?: "/"
        return uri.encodedQuery?.let { "$path?$it" } ?: path
    }

    fun evaluate(script: String, callback: ((String?) -> Unit)? = null) {
        webView.evaluateJavascript(script) { callback?.invoke(it) }
    }

    fun autoSubmitEnrollmentFormIfMatches(token: String) {
        // TODO(webshell): 对照 iOS autoSubmitEnrollmentFormIfMatches
    }

    fun scrollToTop() {
        // TODO(webshell)
    }

    fun onResume() = webView.onResume()

    fun onPause() = webView.onPause()

    fun destroy() {
        (webView.parent as? ViewGroup)?.removeView(webView)
        webView.destroy()
    }

    private inner class Client : WebViewClient() {
        override fun onPageStarted(view: WebView, url: String?, favicon: Bitmap?) {
            bridge?.injectShimIfNeeded(view)
            url?.let(listener::onPageStarted)
        }

        override fun onPageFinished(view: WebView, url: String?) {
            url?.let(listener::onPageLoaded)
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (request.isForMainFrame) {
                listener.onPageLoadFailed(request.url?.toString(), error.description?.toString())
            }
        }

        override fun doUpdateVisitedHistory(view: WebView, url: String?, isReload: Boolean) {
            url?.let(listener::onUrlChanged)
        }

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            // TODO(webshell): 非受信 origin 的外链交给系统浏览器
            return false
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            listener.onRenderProcessGone()
            return true
        }
    }
}
