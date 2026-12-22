package com.antigravity.mobile.web

import android.annotation.SuppressLint
import android.app.AlertDialog
import android.content.Context
import android.graphics.Bitmap
import android.net.Uri
import android.os.Message
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.JsPromptResult
import android.webkit.JsResult
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.EditText

/**
 * 全屏 WebView 的封装，对照 iOS WebViewContainer.swift 的 WebViewControllerBridge + WebViewContainer。
 * 负责：JS/DOM/Cookie 配置、明文 HTTP 拦截、站外链接分流、SPA 原地跳转、自动登录提交、
 * 文件上传（相册/拍照）、网页相机与麦克风权限、JS 弹窗、渲染进程崩溃恢复。
 */
@SuppressLint("SetJavaScriptEnabled")
class WebShell(
    private val context: Context,
    private val listener: Listener,
) {

    interface Listener {
        fun onPageStarted(url: String) {}
        fun onPageLoaded(url: String)
        fun onPageLoadFailed(url: String?, description: String?)
        /** 含 SPA history 变化。 */
        fun onUrlChanged(url: String) {}
        /** 主文档试图通过不安全的明文 HTTP 访问公网地址时触发。 */
        fun onCleartextBlocked(url: String) {}
        /** 站外链接或新窗口链接，由宿主交给系统浏览器打开。 */
        fun onOpenExternalUrl(url: String) {}
        /** 页面内点击 antigravity:// 协议深链。 */
        fun onDeepLinkUri(uri: Uri) {}
        /** 网页文件选择（含拍照上传）；返回 true 表示宿主接管了 filePathCallback。 */
        fun onShowFileChooser(
            filePathCallback: ValueCallback<Array<Uri>>,
            params: WebChromeClient.FileChooserParams,
        ): Boolean = false
        /** 网页申请麦克风/相机权限，由宿主校验白名单并申请 Android 运行时权限后 grant/deny。 */
        fun onWebPermissionRequest(request: PermissionRequest) {
            request.deny()
        }
        /** 渲染进程崩溃，WebView 已不可用，宿主应重建。 */
        fun onRenderProcessGone() {}
    }

    private var bridge: NativeBridge? = null
    private var allowedOrigins: Set<String> = emptySet()

    val webView: WebView = WebView(context).apply {
        layoutParams = ViewGroup.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.MATCH_PARENT,
        )
        overScrollMode = WebView.OVER_SCROLL_IF_CONTENT_SCROLLS
        settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            @Suppress("DEPRECATION")
            databaseEnabled = true
            mediaPlaybackRequiresUserGesture = false
            cacheMode = WebSettings.LOAD_DEFAULT
            allowFileAccess = false
            allowContentAccess = true
            setSupportMultipleWindows(true)
            javaScriptCanOpenWindowsAutomatically = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            useWideViewPort = true
            loadWithOverviewMode = true
            builtInZoomControls = false
            displayZoomControls = false
        }
        webViewClient = Client()
        webChromeClient = ChromeClient()
        val view = this
        CookieManager.getInstance().apply {
            setAcceptCookie(true)
            setAcceptThirdPartyCookies(view, true)
        }
    }

    fun installBridge(bridge: NativeBridge) {
        this.bridge = bridge
        bridge.install(webView, allowedOrigins)
    }

    /** 更新受信服务器 origin 白名单（同步给 NativeBridge 的 document-start 注入规则）。 */
    fun setAllowedOrigins(origins: Collection<String>) {
        val normalized = WebPolicy.normalizeAllowedOrigins(origins)
        allowedOrigins = normalized
        bridge?.updateAllowedOrigins(webView, normalized)
    }

    /** 为本地回环网关写入 HttpOnly 门控 Cookie（对照 iOS configureLocalGateway）。 */
    fun configureLocalGateway(baseOrigin: String, gateCookieName: String, gateToken: String) {
        val cm = CookieManager.getInstance()
        cm.setCookie(baseOrigin, "$gateCookieName=$gateToken; Path=/; HttpOnly; SameSite=Lax")
        cm.flush()
    }

    /** 网络恢复后派发 online 事件、原地重拉断链样式表、并在空容器时自动重载。 */
    fun notifyNetworkRecovered() {
        webView.evaluateJavascript(WebPolicy.buildNetworkRecoveredScript(), null)
    }

    fun getAllowedOrigins(): Set<String> = allowedOrigins

    fun load(url: String) {
        if (!WebPolicy.isMainFrameCleartextAllowed(url)) {
            listener.onCleartextBlocked(url)
            return
        }
        webView.loadUrl(url)
    }

    /** 对照 iOS navigateInPlace：同源且不在登录页时用 SPA 路由原地跳转，否则整页加载。 */
    fun navigateInPlace(path: String, fallbackOrigin: String) {
        val cleanPath = if (path.startsWith("/")) path else "/"
        val curUrl = webView.url
        val curOrigin = WebPolicy.originOf(curUrl)
        val curPath = curUrl?.let { runCatching { Uri.parse(it).path }.getOrNull() }.orEmpty()
        val targetOrigin = WebPolicy.originOf(fallbackOrigin) ?: fallbackOrigin

        if (curOrigin != null &&
            curOrigin.equals(targetOrigin, ignoreCase = true) &&
            !curPath.startsWith("/__agy/")
        ) {
            val script = WebPolicy.buildInPlaceNavigateScript(cleanPath)
            webView.evaluateJavascript(script) { raw ->
                val result = raw?.trim()?.trim('"')
                if (result != "same" && result != "router") {
                    load(targetOrigin + cleanPath)
                }
            }
            return
        }
        load(targetOrigin + cleanPath)
    }

    fun goBack(): Boolean {
        if (!webView.canGoBack()) return false
        webView.goBack()
        return true
    }

    fun reload() {
        val url = webView.url
        if (url != null && !WebPolicy.isMainFrameCleartextAllowed(url)) {
            listener.onCleartextBlocked(url)
            return
        }
        webView.reload()
    }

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

    /** 对照 iOS autoSubmitEnrollmentFormIfMatches：仅对受信页面尝试自动提交扫码登录表单。 */
    fun autoSubmitEnrollmentFormIfMatches(token: String) {
        if (token.isBlank()) return
        if (!WebPolicy.isTrustedOrigin(webView.url, allowedOrigins)) return
        webView.evaluateJavascript(WebPolicy.buildAutoSubmitEnrollmentScript(token), null)
    }

    /** 对照 iOS scrollToTop：平滑滚回当前主滚动容器顶部。 */
    fun scrollToTop(callback: ((Boolean) -> Unit)? = null) {
        webView.evaluateJavascript(WebPolicy.buildScrollToTopScript()) { raw ->
            callback?.invoke(raw == "true")
        }
    }

    fun onResume() = webView.onResume()

    fun onPause() {
        CookieManager.getInstance().flush()
        webView.onPause()
    }

    fun destroy() {
        CookieManager.getInstance().flush()
        bridge?.detach()
        webView.stopLoading()
        (webView.parent as? ViewGroup)?.removeView(webView)
        webView.destroy()
    }

    private inner class Client : WebViewClient() {
        override fun onPageStarted(view: WebView, url: String?, favicon: Bitmap?) {
            bridge?.injectShimIfNeeded(view, url)
            url?.let(listener::onPageStarted)
        }

        override fun onPageFinished(view: WebView, url: String?) {
            CookieManager.getInstance().flush()
            bridge?.injectShimIfNeeded(view, url)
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
            if (!request.isForMainFrame) return false
            val url = request.url?.toString() ?: return false
            return when (WebPolicy.decideNavigation(url, allowedOrigins, isNewWindow = false)) {
                WebPolicy.NavigationDecision.ALLOW -> false
                WebPolicy.NavigationDecision.BLOCK_CLEARTEXT -> {
                    listener.onCleartextBlocked(url)
                    true
                }
                WebPolicy.NavigationDecision.OPEN_EXTERNAL -> {
                    listener.onOpenExternalUrl(url)
                    true
                }
                WebPolicy.NavigationDecision.HANDLE_DEEP_LINK -> {
                    listener.onDeepLinkUri(request.url)
                    true
                }
            }
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            listener.onRenderProcessGone()
            return true
        }
    }

    private inner class ChromeClient : WebChromeClient() {
        override fun onShowFileChooser(
            webView: WebView,
            filePathCallback: ValueCallback<Array<Uri>>,
            fileChooserParams: FileChooserParams,
        ): Boolean = listener.onShowFileChooser(filePathCallback, fileChooserParams)

        override fun onPermissionRequest(request: PermissionRequest) {
            val origin = request.origin?.toString()
            if (!WebPolicy.isTrustedOrigin(origin, allowedOrigins)) {
                request.deny()
                return
            }
            listener.onWebPermissionRequest(request)
        }

        /** target="_blank" 或 window.open 链接：在系统浏览器打开（对照 iOS createWebViewWith）。 */
        override fun onCreateWindow(
            view: WebView,
            isDialog: Boolean,
            isUserGesture: Boolean,
            resultMsg: Message?,
        ): Boolean {
            val hitUrl = view.hitTestResult.extra
            if (!hitUrl.isNullOrBlank()) {
                val decision = WebPolicy.decideNavigation(hitUrl, allowedOrigins, isNewWindow = true)
                if (decision == WebPolicy.NavigationDecision.OPEN_EXTERNAL) {
                    listener.onOpenExternalUrl(hitUrl)
                    return false
                }
            }
            val transport = resultMsg?.obj as? WebView.WebViewTransport ?: return false
            val tempWebView = WebView(context).apply {
                webViewClient = object : WebViewClient() {
                    override fun shouldOverrideUrlLoading(v: WebView, req: WebResourceRequest): Boolean {
                        val target = req.url?.toString()
                        if (!target.isNullOrBlank()) {
                            when (WebPolicy.decideNavigation(target, allowedOrigins, isNewWindow = true)) {
                                WebPolicy.NavigationDecision.OPEN_EXTERNAL -> listener.onOpenExternalUrl(target)
                                WebPolicy.NavigationDecision.HANDLE_DEEP_LINK -> listener.onDeepLinkUri(req.url)
                                else -> Unit
                            }
                        }
                        v.destroy()
                        return true
                    }
                }
            }
            transport.webView = tempWebView
            resultMsg.sendToTarget()
            return true
        }

        override fun onJsAlert(view: WebView, url: String?, message: String?, result: JsResult): Boolean {
            AlertDialog.Builder(context)
                .setMessage(message.orEmpty())
                .setPositiveButton("好") { _, _ -> result.confirm() }
                .setOnCancelListener { result.cancel() }
                .show()
            return true
        }

        override fun onJsConfirm(view: WebView, url: String?, message: String?, result: JsResult): Boolean {
            AlertDialog.Builder(context)
                .setMessage(message.orEmpty())
                .setPositiveButton("确定") { _, _ -> result.confirm() }
                .setNegativeButton("取消") { _, _ -> result.cancel() }
                .setOnCancelListener { result.cancel() }
                .show()
            return true
        }

        override fun onJsPrompt(
            view: WebView,
            url: String?,
            message: String?,
            defaultValue: String?,
            result: JsPromptResult,
        ): Boolean {
            val input = EditText(context).apply { setText(defaultValue.orEmpty()) }
            AlertDialog.Builder(context)
                .setMessage(message.orEmpty())
                .setView(input)
                .setPositiveButton("确定") { _, _ -> result.confirm(input.text.toString()) }
                .setNegativeButton("取消") { _, _ -> result.cancel() }
                .setOnCancelListener { result.cancel() }
                .show()
            return true
        }
    }
}
