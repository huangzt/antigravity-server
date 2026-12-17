package com.antigravity.mobile

import android.app.Application
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.SystemClock
import android.provider.Settings
import com.antigravity.mobile.model.AgyEndpoints
import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.model.RouteProbeResult
import com.antigravity.mobile.model.ServerConfig
import com.antigravity.mobile.push.AgentStatusNotifier
import com.antigravity.mobile.push.PushManager
import com.antigravity.mobile.router.NetworkRouter
import com.antigravity.mobile.web.NativeBridge
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.net.URI
import java.net.URLDecoder

/** AppViewModel 发给 WebView 的指令；MainActivity 收集并作用到 WebShell / NativeBridge 上。ViewModel 不持有 View。 */
sealed interface WebCommand {
    data class Load(val url: String) : WebCommand
    data class NavigateInPlace(val path: String, val fallbackOrigin: String) : WebCommand
    data object Reload : WebCommand
    data class SyncBridgeState(val state: NativeBridge.State) : WebCommand
    data class AutoSubmitEnrollment(val token: String) : WebCommand
}

/** 对照 iOS AppViewModel 的 @Published 字段。 */
data class AppUiState(
    val config: ServerConfig,
    val activeOrigin: String? = null,
    val activeKind: RouteKind = RouteKind.PUBLIC_DOMAIN,
    val activeLatencyMs: Int? = null,
    val probeResults: List<RouteProbeResult> = emptyList(),
    val isRouting: Boolean = false,
    val isOffline: Boolean = false,
    val toastMessage: String? = null,
)

/**
 * 进程级状态中心，对照 ios-app/Sources/ViewModels/AppViewModel.swift。
 * 不是 androidx ViewModel：由 AntigravityApp 持有，生命周期 = 进程，便于 Onboarding/设置/主页面共享。
 * 所有状态只在主线程读写（scope 为 Dispatchers.Main.immediate）。
 *
 * 与 iOS 的差异：
 * - Android 冷启动时 MainActivity 先自己加载 initialUrl()（上次 origin + 上次 /c/<id>），
 *   evaluateAndConnect 把这次加载视为“当前页面”，选中线路同源时不再重复 Load。
 * - iOS 由 WKWebView 自己恢复对话；Android 在 onUrlChanged/onPageLoaded 里记下 lastConversationPath。
 * - iOS LiveActivityManager.syncSessionCookies 在 Android 上不需要：原生请求直接用 CookieManager 的 cookie。
 */
class AppViewModel(private val app: Application) {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    private val _state = MutableStateFlow(AppUiState(config = ServerConfig.load(app)))
    val state: StateFlow<AppUiState> = _state.asStateFlow()

    private val _webCommands = Channel<WebCommand>(Channel.BUFFERED)
    /** 只应有一个收集者（MainActivity）；未收集时指令会被缓冲。 */
    val webCommands: Flow<WebCommand> = _webCommands.receiveAsFlow()

    val config: ServerConfig
        get() = _state.value.config

    /** WebShell 最近一次上报的完整 URL。 */
    var currentUrl: String? = null
        private set

    /** 最近一次让 WebView 加载的 URL（initialUrl 或 Load 指令），页面回调之前用来判断“当前在哪条线”。 */
    private var lastRequestedUrl: String? = null
    /** 最近一次主文档加载失败的 URL；直到下一次成功加载或发出新的 Load 才清掉。选线时据此决定同源也要重新加载。 */
    private var failedMainUrl: String? = null
    /** WebView 会对失败页也回调 onPageFinished，记下来忽略那一次。 */
    private var skipFinishedUrl: String? = null
    /** 对照 iOS lastRouteCheckAt（单调时钟毫秒）。 */
    private var lastRouteCheckAtMs: Long = Long.MIN_VALUE / 2
    private var toastJob: Job? = null
    private var pendingAutoEnrollToken: String? = null

    init {
        // 迁移旧数据：之前保存过的 http://公网域名 升级成 https://（明文只放行局域网）
        val secured = config.secured()
        if (secured != config) updateConfig { secured }
        setupObservers()
    }

    /** 对照 iOS setupObservers：拿到推送 token 就上报；有待打开的深链就尝试打开。 */
    private fun setupObservers() {
        scope.launch {
            PushManager.state.map { it.token }.filterNotNull().distinctUntilChanged().collect {
                registerPushIfPossible()
            }
        }
        scope.launch {
            PushManager.pendingDeepLinkPath.filterNotNull().collect {
                openPendingDeepLinkIfPossible()
            }
        }
    }

    fun updateConfig(transform: (ServerConfig) -> ServerConfig) {
        val next = transform(config)
        if (next == config) return
        next.save(app)
        _state.update { it.copy(config = next) }
    }

    fun send(command: WebCommand) {
        if (command is WebCommand.Load) {
            // 兜底：不允许明文的 http://公网 地址一律不加载
            if (!ServerConfig.isCleartextAllowed(command.url)) {
                showToast(INSECURE_REFUSED_TOAST)
                return
            }
            lastRequestedUrl = command.url
            failedMainUrl = null
        }
        _webCommands.trySend(command)
    }

    /** 冷启动时 WebView 首先加载的 URL；没有任何地址时返回 null（应进入 Onboarding）。调用方会立刻加载它。 */
    fun initialUrl(): String? {
        val origin = config.lastActiveOrigin?.let(ServerConfig::normalizeOrigin)
            ?: config.allOrigins.firstOrNull()?.origin
            ?: return null
        val url = origin + (config.lastConversationPath ?: "/")
        lastRequestedUrl = url
        return url
    }

    // ---- 引导 / 扫码 ----

    /** 对照 iOS saveInitialSetup：只覆盖填了且合法的字段，开启局域网优先，然后强制选线。局域网可填多个（逗号/换行/空格分隔）。 */
    fun saveInitialSetup(publicRaw: String, lanRaw: String) {
        val pub = ServerConfig.normalizeSecureOrigin(publicRaw)
        val lanResults = lanRaw.split(',', '\n', ' ', '，').mapNotNull { ServerConfig.normalizeSecureOrigin(it) }
        val lans = lanResults.map { it.origin }.distinct()
        updateConfig { c ->
            c.copy(
                publicURL = pub?.origin ?: c.publicURL,
                lanURLs = if (lans.isNotEmpty()) lans else c.lanURLs,
                preferLAN = true,
            )
        }
        if (pub?.upgraded == true || lanResults.any { it.upgraded }) showToast(UPGRADED_TOAST)
        scope.launch { evaluateAndConnect(forceSwitch = true, showToastOnSwitch = false) }
    }

    /** 处理扫码结果；成功返回 null，失败返回给用户看的错误信息。对照 iOS handleScannedQR。 */
    fun handleScannedQR(raw: String): String? {
        val trimmed = raw.trim()
        val secure = ServerConfig.normalizeSecureOrigin(trimmed) ?: return "二维码内容不是有效的服务器地址"
        val origin = secure.origin
        // 像 192.168.1.8:8080 这样不带协议的内容 java.net.URI 解析不了，这种情况下没有 path/query，按纯地址处理
        val uri = try { URI(trimmed) } catch (_: Exception) { null }

        val isLAN = ServerConfig.isLANOrigin(origin)
        updateConfig { c ->
            c.copy(
                lanURLs = if (isLAN && c.lanURLs.none { it.equals(origin, ignoreCase = true) }) listOf(origin) + c.lanURLs else c.lanURLs,
                publicURL = if (isLAN) c.publicURL else origin,
                preferLAN = true,
                lastActiveOrigin = origin,
            )
        }
        _state.update {
            it.copy(
                activeOrigin = origin,
                activeKind = if (isLAN) RouteKind.LAN else RouteKind.PUBLIC_DOMAIN,
                activeLatencyMs = null,
                isOffline = false,
            )
        }
        lastRouteCheckAtMs = now()

        val token = queryParam(uri?.rawQuery, "t")?.trim().orEmpty()
        if (uri != null && uri.path == AgyEndpoints.LOGIN && token.isNotEmpty()) {
            pendingAutoEnrollToken = token
            // 用（可能已升级成 https 的）origin 重新拼登录链接，保留 path 与 query
            send(WebCommand.Load(origin + uri.rawPath + (uri.rawQuery?.let { "?$it" } ?: "")))
            showToast(if (secure.upgraded) "扫码成功，$UPGRADED_TOAST，正在自动登录…" else "扫码成功，正在自动登录…")
            return null
        }
        pendingAutoEnrollToken = null
        send(WebCommand.Load("$origin/"))
        showToast(if (secure.upgraded) "已自动配置服务器地址，$UPGRADED_TOAST" else "已自动配置服务器地址")
        return null
    }

    // ---- 生命周期 / 选线 ----

    /** 对照 iOS onSceneBecomeActive：清角标、刷新权限、同步状态通知；已连接时先开深链，12 秒内不重复测速。 */
    fun onForeground() {
        PushManager.clearBadge(app)
        PushManager.refreshPermissionStatus(app)
        if (!config.hasAnyRoute) return
        val s = _state.value
        val syncOrigin = s.activeOrigin ?: config.lastActiveOrigin
        if (config.liveActivityEnabled && syncOrigin != null) {
            scope.launch { AgentStatusNotifier.syncActiveFromServer(app, syncOrigin, force = false) }
        }
        if (s.activeOrigin != null && !s.isOffline) {
            openPendingDeepLinkIfPossible()
            if (now() - lastRouteCheckAtMs < FOREGROUND_RECHECK_THROTTLE_MS) return
        }
        scope.launch { evaluateAndConnect(forceSwitch = false, showToastOnSwitch = true) }
    }

    /** 对照 iOS onSceneWillBackground：进后台前强制同步一次智能体状态。 */
    fun onBackground() {
        if (!config.hasAnyRoute || !config.liveActivityEnabled) return
        val origin = _state.value.activeOrigin ?: return
        scope.launch { AgentStatusNotifier.syncActiveFromServer(app, origin, force = true) }
    }

    /** 对照 iOS evaluateAndConnect：并发测速 → 选线 → 必要时切换（交接或直连）。 */
    suspend fun evaluateAndConnect(forceSwitch: Boolean, showToastOnSwitch: Boolean) {
        if (!config.hasAnyRoute) return
        if (_state.value.isRouting) return
        _state.update { it.copy(isRouting = true) }
        lastRouteCheckAtMs = now()
        try {
            val selection = NetworkRouter.findBestRoute(config)
            val all = selection.results
            _state.update { it.copy(probeResults = all) }

            val target = selection.selected
            if (target == null) {
                if (_state.value.activeOrigin == null) {
                    _state.update { it.copy(isOffline = true) }
                } else {
                    showToast("当前网络暂不可达，请检查 Wi-Fi 或移动数据")
                }
                return
            }

            _state.update { it.copy(isOffline = false) }
            val active = _state.value.activeOrigin
            // Android：冷启动时页面已由 MainActivity 按 initialUrl 加载，视为当前线路
            val current = active ?: NetworkRouter.originOf(currentUrl ?: lastRequestedUrl)

            if (current == null) {
                val deepLink = PushManager.consumeDeepLinkPath() ?: "/"
                dismissEndedStatusIfConversation(deepLink)
                markActive(target.origin, target.kind, target.latencyMs)
                send(WebCommand.Load(target.origin + deepLink))
                if (showToastOnSwitch && target.latencyMs != null) {
                    showToast("已连接${target.kind.displayName} · ${target.latencyMs}ms")
                }
                return
            }

            if (current.equals(target.origin, ignoreCase = true)) {
                val failed = failedMainUrl
                if (NetworkRouter.needsReloadAfterFailure(failed, target.origin)) {
                    // 页面停在出错页（比如冷启动 initialUrl 失败后服务恢复）：同源也要重新加载，对照 iOS current==nil 分支
                    val deepLink = PushManager.consumeDeepLinkPath()
                    if (deepLink != null) dismissEndedStatusIfConversation(deepLink)
                    markActive(target.origin, target.kind, target.latencyMs)
                    send(WebCommand.Load(target.origin + (deepLink ?: NetworkRouter.sanitizeNextPath(NetworkRouter.pathOf(failed)))))
                    if (showToastOnSwitch && target.latencyMs != null) {
                        showToast("已连接${target.kind.displayName} · ${target.latencyMs}ms")
                    }
                    return
                }
                if (active == null) markActive(target.origin, target.kind, target.latencyMs)
                else _state.update { it.copy(activeKind = target.kind, activeLatencyMs = target.latencyMs) }
                openPendingDeepLinkIfPossible()
                return
            }

            val currentStillAlive = all.firstOrNull { it.origin.equals(current, ignoreCase = true) }?.reachable ?: false
            val currentKind = if (active != null) _state.value.activeKind else config.routeKind(current)
            val doSwitch = NetworkRouter.shouldSwitch(
                forceSwitch = forceSwitch,
                currentStillAlive = currentStillAlive,
                preferLAN = config.preferLAN,
                target = target,
                currentOrigin = current,
                currentKind = currentKind,
            )
            if (doSwitch) {
                switchToRoute(target.origin, target.kind, target.latencyMs, currentStillAlive, showToastOnSwitch)
            } else {
                if (active == null) markActive(current, currentKind, all.firstOrNull { it.origin == current }?.latencyMs)
                openPendingDeepLinkIfPossible()
            }
        } finally {
            _state.update { it.copy(isRouting = false) }
        }
    }

    /**
     * 对照 iOS switchToRoute：当前线路还活着 → 用一次性 token 交接（免密，保留当前 /c/<id> 或深链）；
     * 否则直接加载目标 origin + 当前路径。
     */
    suspend fun switchToRoute(
        targetOrigin: String,
        kind: RouteKind,
        latencyMs: Int?,
        currentReachable: Boolean,
        showToast: Boolean,
    ) {
        val norm = ServerConfig.normalizeOrigin(targetOrigin) ?: return
        val previous = _state.value.activeOrigin ?: NetworkRouter.originOf(currentUrl ?: lastRequestedUrl)
        val deepLink = PushManager.consumeDeepLinkPath()
        if (deepLink != null) dismissEndedStatusIfConversation(deepLink)
        val nextPath = deepLink ?: currentPagePath()

        markActive(norm, kind, latencyMs)

        val url = if (currentReachable) {
            NetworkRouter.resolveSwitchUrl(previous, norm, nextPath)
        } else {
            norm + NetworkRouter.sanitizeNextPath(nextPath)
        }
        send(WebCommand.Load(url))

        if (showToast) {
            showToast(if (latencyMs != null) "已切换至${kind.displayName} · ${latencyMs}ms" else "已切换至${kind.displayName}")
        }
    }

    /** 网页里 __agyNativeApp.switchRoute(origin) 或设置页手动切线。对照 iOS 设置页点选线路。 */
    fun requestSwitchRoute(origin: String) {
        val norm = ServerConfig.normalizeOrigin(origin) ?: return
        if (!ServerConfig.isCleartextAllowed(norm)) {
            showToast(INSECURE_REFUSED_TOAST)
            return
        }
        val s = _state.value
        if (norm.equals(s.activeOrigin, ignoreCase = true)) return
        val probe = s.probeResults.firstOrNull { it.origin.equals(norm, ignoreCase = true) }
        // 没测过当前线路时按“活着”处理：交接失败会自动回落到直连
        val curAlive = s.probeResults.firstOrNull { it.origin.equals(s.activeOrigin, ignoreCase = true) }?.reachable ?: true
        scope.launch {
            switchToRoute(norm, probe?.kind ?: config.routeKind(norm), probe?.latencyMs, currentReachable = curAlive, showToast = true)
        }
    }

    // ---- WebView 回调 ----

    /** 对照 iOS onPageLoaded：更新当前线路；登录页只处理自动登记；否则同步局域网地址、注册推送、同步状态、开深链。 */
    fun onPageLoaded(url: String) {
        if (url == skipFinishedUrl) {
            skipFinishedUrl = null
            return
        }
        val origin = NetworkRouter.originOf(url) ?: return
        currentUrl = url
        failedMainUrl = null
        _state.update { it.copy(activeOrigin = origin, activeKind = config.routeKind(origin), isOffline = false) }
        rememberConversation(url)

        if (NetworkRouter.pathOf(url).startsWith(AgyEndpoints.LOGIN)) {
            pendingAutoEnrollToken?.let { tok ->
                pendingAutoEnrollToken = null
                send(WebCommand.AutoSubmitEnrollment(tok))
            }
            return
        }

        scope.launch {
            syncDiscoveredLANRoutes(origin)
            registerPushIfPossible()
            if (config.liveActivityEnabled) AgentStatusNotifier.syncActiveFromServer(app, origin, force = false)
            openPendingDeepLinkIfPossible()
        }
    }

    /** SPA 内部跳转（history.pushState）也会回调这里：记住最后打开的对话。 */
    fun onUrlChanged(url: String) {
        if (NetworkRouter.originOf(url) == null) return
        currentUrl = url
        rememberConversation(url)
    }

    /** 对照 iOS onPageLoadFailed：当前线路加载失败（比如走出 Wi-Fi）→ 立即强制重新选线，换到另一条可达线路。 */
    fun onPageLoadFailed(url: String?, description: String?) {
        if (url != null && NetworkRouter.originOf(url) == null) return
        failedMainUrl = url ?: currentUrl ?: lastRequestedUrl
        skipFinishedUrl = url
        if (!config.hasAnyRoute) return
        scope.launch { evaluateAndConnect(forceSwitch = true, showToastOnSwitch = true) }
    }

    /** 对照 iOS openPendingDeepLinkIfPossible：已连接时取出待打开的深链，在页面内跳转。 */
    fun openPendingDeepLinkIfPossible() {
        val origin = _state.value.activeOrigin ?: return
        val path = PushManager.consumeDeepLinkPath() ?: return
        dismissEndedStatusIfConversation(path)
        send(WebCommand.NavigateInPlace(path, origin))
    }

    /** 对照 iOS handleIncomingURL：antigravity://c/<id>、antigravity://cascade/<id> → /c/<id>；antigravity://home → /。 */
    fun handleIncomingUri(uri: Uri) {
        val path = incomingPathFor(uri.scheme, uri.host, uri.pathSegments.orEmpty()) ?: return
        NetworkRouter.conversationIdOf(path)?.let { AgentStatusNotifier.dismissIfEnded(app, it) }
        // PushManager 只公开了从 Intent 写入深链的入口，借用它（同时复用 sanitizeDeepLinkPath）
        PushManager.handleNotificationIntent(Intent().putExtra(PushManager.EXTRA_DEEP_LINK, path))
        openPendingDeepLinkIfPossible()
    }

    // ---- 推送 / 状态通知 ----

    /** 对照 iOS registerAPNSIfPossible：把 FCM token 上报到当前线路，并把结果写回网页桥状态。 */
    suspend fun registerPushIfPossible() {
        val origin = _state.value.activeOrigin ?: return
        if (!config.pushEnabled) {
            send(WebCommand.SyncBridgeState(NativeBridge.State(apnsEnabled = false, apnsReady = false, apnsHint = "")))
            return
        }
        val token = PushManager.state.value.token ?: PushManager.fetchToken()
        if (token.isNullOrEmpty()) {
            val hint = when {
                !PushManager.isFirebaseAvailable -> "此安装包未内置 Firebase 配置（google-services.json），暂不支持原生推送。"
                !PushManager.state.value.permissionGranted -> "请在系统「设置 → 应用 → Antigravity → 通知」中允许通知。"
                else -> "正在获取推送令牌，稍后会自动激活。"
            }
            send(WebCommand.SyncBridgeState(NativeBridge.State(apnsEnabled = true, apnsReady = false, apnsHint = hint)))
            return
        }
        val res = PushManager.registerWithServer(origin, token, deviceLabel())
        if (res.ok) {
            val state = if (res.configured) {
                NativeBridge.State(apnsEnabled = true, apnsReady = true, apnsHint = "")
            } else {
                NativeBridge.State(
                    apnsEnabled = true,
                    apnsReady = false,
                    apnsHint = "设备已登记，请在 Mac 端配置 FCM 服务账号（见 docs/android-fcm-push.md）后重启 agy-server 即可开启原生推送。",
                )
            }
            send(WebCommand.SyncBridgeState(state))
        }
    }

    /** 对照 iOS setPushEnabled。系统通知权限弹窗需要 Activity，由 MainActivity 调 PushManager.requestPermissionIfNeeded。 */
    fun setPushEnabled(enabled: Boolean) {
        updateConfig { it.copy(pushEnabled = enabled) }
        scope.launch {
            if (enabled) {
                PushManager.refreshPermissionStatus(app)
                registerPushIfPossible()
                showToast("已开启本机推送通知")
            } else {
                val origin = _state.value.activeOrigin
                val token = PushManager.state.value.token
                if (origin != null && token != null) PushManager.unregisterFromServer(origin, token)
                send(WebCommand.SyncBridgeState(NativeBridge.State(apnsEnabled = false, apnsReady = false, apnsHint = "")))
                showToast("已关闭本机推送通知")
            }
        }
    }

    fun sendTestPush() {
        if (!config.pushEnabled) {
            showToast("推送通知当前已关闭，请先开启")
            return
        }
        val origin = _state.value.activeOrigin ?: run {
            showToast("尚未连接服务器")
            return
        }
        scope.launch {
            val res = PushManager.sendTestPush(origin, PushManager.state.value.token)
            showToast(res.message)
        }
    }

    /** 对照 iOS setLiveActivityEnabled：Android 上对应 AgentStatusNotifier 的常驻状态通知。 */
    fun setLiveActivityEnabled(enabled: Boolean) {
        updateConfig { it.copy(liveActivityEnabled = enabled) }
        scope.launch {
            if (enabled) {
                AgentStatusNotifier.startObserving(app)
                _state.value.activeOrigin?.let { AgentStatusNotifier.syncActiveFromServer(app, it, force = true) }
                showToast("已开启智能体实时状态通知")
            } else {
                AgentStatusNotifier.dismissAll(app)
                AgentStatusNotifier.stopObserving()
                showToast("已关闭智能体实时状态通知")
            }
        }
    }

    /** 对照 iOS sendTestLiveActivity。 */
    fun sendTestAgentStatus() {
        if (!config.liveActivityEnabled) {
            showToast("请先开启智能体实时状态通知")
            return
        }
        val origin = _state.value.activeOrigin ?: run {
            showToast("尚未连接服务器")
            return
        }
        scope.launch {
            val res = AgentStatusNotifier.sendTest(app, origin)
            showToast(res.message)
        }
    }

    // ---- 设置页地址管理（对照 iOS：只改配置，不自动重新选线；设置页有“重新测速”按钮） ----

    fun updatePublicURL(raw: String) {
        val secure = ServerConfig.normalizeSecureOrigin(raw)
        updateConfig { it.copy(publicURL = secure?.origin.orEmpty()) }
        if (secure?.upgraded == true) showToast(UPGRADED_TOAST)
    }

    /** 地址无效返回 false；已存在视为成功（与 iOS 一致）。 */
    fun addLANURL(raw: String): Boolean {
        val secure = ServerConfig.normalizeSecureOrigin(raw) ?: return false
        val norm = secure.origin
        if (config.lanURLs.none { it.equals(norm, ignoreCase = true) }) {
            updateConfig { it.copy(lanURLs = it.lanURLs + norm) }
        }
        if (secure.upgraded) showToast(UPGRADED_TOAST)
        return true
    }

    fun removeLANURL(origin: String) {
        updateConfig { c -> c.copy(lanURLs = c.lanURLs.filterNot { it.equals(origin, ignoreCase = true) }) }
    }

    fun setPreferLAN(prefer: Boolean) {
        updateConfig { it.copy(preferLAN = prefer) }
    }

    // ---- Toast（对照 iOS：2.6 秒后自动消失） ----

    fun showToast(message: String) {
        toastJob?.cancel()
        _state.update { it.copy(toastMessage = message) }
        toastJob = scope.launch {
            delay(TOAST_DURATION_MS)
            _state.update { if (it.toastMessage == message) it.copy(toastMessage = null) else it }
        }
    }

    fun clearToast() {
        _state.update { it.copy(toastMessage = null) }
    }

    // ---- 内部 ----

    private fun markActive(origin: String, kind: RouteKind, latencyMs: Int?) {
        _state.update { it.copy(activeOrigin = origin, activeKind = kind, activeLatencyMs = latencyMs, isOffline = false) }
        updateConfig { it.copy(lastActiveOrigin = origin) }
    }

    /** 当前页面路径（含 query）；还没有页面回调时用上次记住的对话。对照 iOS bridge.currentPath()。 */
    private fun currentPagePath(): String {
        val url = currentUrl ?: lastRequestedUrl
        return if (url != null) NetworkRouter.sanitizeNextPath(NetworkRouter.pathOf(url))
        else config.lastConversationPath ?: "/"
    }

    private fun rememberConversation(url: String) {
        val conv = NetworkRouter.conversationPathOf(url) ?: return
        if (conv != config.lastConversationPath) updateConfig { it.copy(lastConversationPath = conv) }
    }

    /** 对照 iOS syncDiscoveredLANRoutes。 */
    private suspend fun syncDiscoveredLANRoutes(origin: String) {
        val discovered = NetworkRouter.fetchDiscoveredRoutes(origin)
        val merged = NetworkRouter.mergeDiscoveredRoutes(config, discovered) ?: return
        updateConfig { c -> c.copy(publicURL = merged.publicURL, lanURLs = merged.lanURLs) }
    }

    private fun dismissEndedStatusIfConversation(path: String) {
        NetworkRouter.conversationIdOf(path)?.let { AgentStatusNotifier.dismissIfEnded(app, it) }
    }

    private fun deviceLabel(): String {
        val name = try { Settings.Global.getString(app.contentResolver, "device_name") } catch (_: Exception) { null }
        return name?.takeIf { it.isNotBlank() } ?: "${Build.MANUFACTURER} ${Build.MODEL}".trim()
    }

    private fun now(): Long = SystemClock.elapsedRealtime()

    companion object {
        const val FOREGROUND_RECHECK_THROTTLE_MS = 12_000L
        const val TOAST_DURATION_MS = 2_600L
        /** 明文 http 只放行局域网（对照 iOS ATS NSAllowsLocalNetworking）。 */
        const val UPGRADED_TOAST = "公网地址已自动改用 HTTPS 安全连接"
        const val INSECURE_REFUSED_TOAST = "已拒绝通过不安全的 HTTP 连接公网地址，请改用 HTTPS"

        /** handleIncomingUri 的纯逻辑部分，便于单测。非 antigravity 协议或无法识别返回 null。 */
        fun incomingPathFor(scheme: String?, host: String?, pathSegments: List<String>): String? {
            if (!scheme.equals("antigravity", ignoreCase = true)) return null
            val h = host.orEmpty().lowercase()
            val parts = pathSegments.filter { it.isNotEmpty() && it != "/" }
            return when {
                (h == "c" || h == "cascade") && parts.isNotEmpty() -> "/c/${parts.first()}"
                h == "home" -> "/"
                else -> null
            }
        }

        /** 取 query 里第一个 name 参数（URL 解码）。 */
        fun queryParam(rawQuery: String?, name: String): String? {
            if (rawQuery.isNullOrEmpty()) return null
            for (pair in rawQuery.split('&')) {
                val k = pair.substringBefore('=')
                if (k == name) {
                    val v = if (pair.contains('=')) pair.substringAfter('=') else ""
                    return try { URLDecoder.decode(v, "UTF-8") } catch (_: Exception) { v }
                }
            }
            return null
        }
    }
}
