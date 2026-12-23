package com.antigravity.mobile

import android.app.Application
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.SystemClock
import android.provider.Settings
import android.webkit.CookieManager
import com.antigravity.mobile.model.AgyEndpoints
import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.model.RouteProbeResult
import com.antigravity.mobile.model.ServerConfig
import com.antigravity.mobile.offline.BundleSyncResult
import com.antigravity.mobile.offline.LocalGateway
import com.antigravity.mobile.offline.OfflineBundleStore
import com.antigravity.mobile.offline.SessionCookieStore
import com.antigravity.mobile.push.AgentStatusNotifier
import com.antigravity.mobile.push.PushHttp
import com.antigravity.mobile.push.PushManager
import com.antigravity.mobile.router.NetworkPathWatcher
import com.antigravity.mobile.router.NetworkRouter
import com.antigravity.mobile.web.NativeBridge
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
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
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.net.URI
import java.net.URLDecoder

/** AppViewModel 发给 WebView 的指令；MainActivity 收集并作用到 WebShell / NativeBridge 上。ViewModel 不持有 View。 */
sealed interface WebCommand {
    data class ConfigureLocalGateway(val baseOrigin: String, val gateCookieName: String, val gateToken: String) : WebCommand
    data class Load(val url: String) : WebCommand
    data class NavigateInPlace(val path: String, val fallbackOrigin: String) : WebCommand
    data object NotifyNetworkRecovered : WebCommand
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
    val gatewayBaseOrigin: String? = null,
    val probeResults: List<RouteProbeResult> = emptyList(),
    val isRouting: Boolean = false,
    val isOffline: Boolean = false,
    val toastMessage: String? = null,
    val offlineBundleVersion: String? = null,
    val offlineBundleSizeBytes: Long = 0L,
    val pendingUpdateVersion: String? = null,
    val isCheckingBundleUpdate: Boolean = false,
    val showPendingUpdateBanner: Boolean = false,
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

    val bundleStore = OfflineBundleStore(File(app.noBackupFilesDir, "OfflineWebBundles"))
    val gateway = LocalGateway(bundleStore = bundleStore)
    private val pathWatcher = NetworkPathWatcher(app)

    /** WebShell 最近一次上报的完整 URL。 */
    var currentUrl: String? = null
        private set

    val gatewayBaseOrigin: String?
        get() = if (gateway.port > 0) gateway.baseOrigin else null

    /** 最近一次让 WebView 加载的 URL。 */
    private var lastRequestedUrl: String? = null
    /** 最近一次主文档加载失败的 URL。 */
    private var failedMainUrl: String? = null
    /** WebView 会对失败页也回调 onPageFinished，记下来忽略那一次。 */
    private var skipFinishedUrl: String? = null
    /** 对照 iOS lastRouteCheckAt / lastBundleCheckAt（单调时钟毫秒）。 */
    private var lastRouteCheckAtMs: Long = Long.MIN_VALUE / 2
    private var lastBundleCheckAtMs: Long = Long.MIN_VALUE / 2
    private var hasStartedInitialBoot = false
    private var hasLoadedInitialPage = false
    private var lastBoundGatewayPort: Int = 0
    private var isInForeground = true
    private var lastPathSatisfied = true
    private var lastObservedPathFingerprint = ""
    private var enteredBackgroundAtMs: Long? = null
    private var needsReconnectRecovery = false
    private var shouldResetConnectionsOnRecovery = false
    private var shouldForceFullResetOnRecovery = false
    private var isReconnectingAfterWeakNet = false
    private var pendingRouteReeval = false
    private var pendingForceSwitch = false
    private var gatewayEnsureDeferred: Deferred<Boolean>? = null
    private var gatewayEnsureIncludesProbe = false
    private var reconnectRetryJob: Job? = null
    private var bundleCheckLoopJob: Job? = null
    private var lastApnsReady = false
    private var lastApnsHint = ""
    private var dismissedPendingVersion: String? = null
    private var toastJob: Job? = null
    private var pendingAutoEnrollToken: String? = null
    private var pendingDirectOnlinePath: String? = null

    init {
        SessionCookieStore.init(app)
        // 迁移旧数据：之前保存过的 http://公网域名 升级成 https://（明文只放行局域网）
        val secured = config.secured()
        if (secured != config) updateConfig { secured }
        refreshOfflineCacheStats()
        setupObservers()
        setupGatewayCallbacks()
        pathWatcher.start()
        if (config.offlineModeEnabled) {
            scope.launch { ensureGatewayStartedAndRecoverIfNeeded() }
        }
    }

    private fun setupGatewayCallbacks() {
        gateway.onAuthExpired = {
            scope.launch {
                if (!config.offlineModeEnabled) return@launch
                val curPath = NetworkRouter.pathOf(currentUrl)
                if (!curPath.startsWith(AgyEndpoints.LOGIN)) {
                    ensureGatewayStartedAndRecoverIfNeeded()
                    if (gateway.port > 0) send(WebCommand.Load(gateway.url(AgyEndpoints.LOGIN)))
                }
            }
        }
        gateway.onUpstreamFailed = { failedOrigin ->
            scope.launch {
                if (!config.offlineModeEnabled || !config.hasAnyRoute) return@launch
                val s = _state.value
                if (s.activeOrigin == null || s.activeOrigin.equals(failedOrigin, ignoreCase = true)) {
                    needsReconnectRecovery = true
                }
                if (isInForeground) {
                    scheduleReconnectRetryLoop()
                }
                if (s.isRouting) {
                    pendingRouteReeval = true
                    pendingForceSwitch = true
                    return@launch
                }
                if (now() - lastRouteCheckAtMs >= 800L) {
                    evaluateAndConnect(forceSwitch = true, showToastOnSwitch = true)
                }
            }
        }
        gateway.onFirstLiveHTMLServed = {
            scope.launch {
                delay(800L)
                if (config.offlineModeEnabled) {
                    checkOfflineBundleUpdate(force = false)
                }
            }
        }
        pathWatcher.onPathChanged = { isSatisfied, fingerprint, _ ->
            scope.launch {
                if (!config.hasAnyRoute) return@launch
                val interfaceChanged = lastObservedPathFingerprint.isNotEmpty() && fingerprint != lastObservedPathFingerprint
                lastObservedPathFingerprint = fingerprint
                if (isSatisfied) {
                    val recoveredFromOffline = !lastPathSatisfied
                    lastPathSatisfied = true
                    if (recoveredFromOffline || interfaceChanged) {
                        needsReconnectRecovery = true
                        shouldResetConnectionsOnRecovery = true
                        shouldForceFullResetOnRecovery = true
                        if (isInForeground && config.offlineModeEnabled && hasLoadedInitialPage) {
                            gateway.prepareForRouteChange()
                        }
                    }
                    if (isInForeground) {
                        evaluateAndConnect(forceSwitch = interfaceChanged, showToastOnSwitch = true)
                    }
                } else {
                    lastPathSatisfied = false
                    needsReconnectRecovery = true
                    shouldResetConnectionsOnRecovery = true
                    shouldForceFullResetOnRecovery = true
                    if (config.offlineModeEnabled && hasLoadedInitialPage) {
                        gateway.prepareForRouteChange()
                    }
                    if (_state.value.activeOrigin != null) {
                        showToast("网络已断开，等待恢复连接…")
                    }
                }
            }
        }
    }

    suspend fun ensureGatewayStartedAndRecoverIfNeeded(forceProbe: Boolean = false): Boolean {
        if (!config.offlineModeEnabled) return false
        val existing = gatewayEnsureDeferred
        if (existing != null) {
            val restartedByExisting = existing.await()
            if (!forceProbe || restartedByExisting || gatewayEnsureIncludesProbe) {
                return restartedByExisting
            }
        }
        gatewayEnsureIncludesProbe = forceProbe
        val deferred = scope.async {
            val previousPort = lastBoundGatewayPort
            val (port, didRestartListener) = withContext(Dispatchers.IO) {
                if (forceProbe && gateway.port > 0) {
                    val alive = gateway.probeListenerAlive(350L)
                    if (!alive) {
                        gateway.restartListener() to true
                    } else {
                        gateway.ensureStarted() to false
                    }
                } else {
                    gateway.ensureStarted() to false
                }
            }
            if (port <= 0) return@async false
            lastBoundGatewayPort = port
            val base = gateway.baseOrigin
            _state.update { if (it.gatewayBaseOrigin == base) it else it.copy(gatewayBaseOrigin = base) }
            send(WebCommand.ConfigureLocalGateway(base, LocalGateway.LOCAL_GATE_COOKIE_NAME, gateway.gateToken))
            if (didRestartListener) {
                needsReconnectRecovery = true
                shouldResetConnectionsOnRecovery = true
                shouldForceFullResetOnRecovery = true
            }
            if (hasLoadedInitialPage && previousPort != 0 && port != previousPort) {
                val path = currentPagePath()
                send(WebCommand.Load(gateway.url(path)))
            } else if (hasLoadedInitialPage && didRestartListener && gateway.activeUpstream != null) {
                send(WebCommand.NotifyNetworkRecovered)
            }
            didRestartListener
        }
        gatewayEnsureDeferred = deferred
        return try {
            deferred.await()
        } finally {
            if (gatewayEnsureDeferred === deferred) {
                gatewayEnsureDeferred = null
                gatewayEnsureIncludesProbe = false
            }
        }
    }

    private fun migrateLegacyWebViewSessionIfNeeded() {
        if (!SessionCookieStore.load().isNullOrEmpty()) return
        for (item in config.allOrigins) {
            val raw = try { CookieManager.getInstance().getCookie(item.origin) } catch (_: Throwable) { null }
            val token = PushHttp.extractCookie(raw, PushHttp.SESSION_COOKIE)
            if (!token.isNullOrEmpty()) {
                SessionCookieStore.save(token)
                return
            }
        }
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

    /** 渲染进程崩溃后的兜底重载地址。 */
    fun fallbackReloadUrl(): String? {
        if (config.offlineModeEnabled && gateway.port > 0) {
            return gateway.url(config.lastConversationPath ?: "/")
        }
        return initialUrl()
    }

    /** 冷启动时 WebView 首先加载的 URL；没有任何地址时返回 null（应进入 Onboarding）。 */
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
                manualLANURLs = if (lans.isNotEmpty()) lans else c.manualLANURLs,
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
                manualLANURLs = if (isLAN && c.manualLANURLs.none { it.equals(origin, ignoreCase = true) }) listOf(origin) + c.manualLANURLs else c.manualLANURLs,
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
        hasStartedInitialBoot = true
        hasLoadedInitialPage = true

        val token = queryParam(uri?.rawQuery, "t")?.trim().orEmpty()
        val isLoginEnroll = uri != null && uri.path == AgyEndpoints.LOGIN && token.isNotEmpty()
        pendingAutoEnrollToken = if (isLoginEnroll) token else null

        scope.launch {
            val targetPath = if (isLoginEnroll) uri!!.rawPath + (uri.rawQuery?.let { "?$it" } ?: "") else "/"
            if (config.offlineModeEnabled) {
                ensureGatewayStartedAndRecoverIfNeeded()
                gateway.switchUpstream(origin)
                pushNativeBridgeState()
                send(WebCommand.Load(gateway.url(targetPath)))
            } else {
                pushNativeBridgeState()
                send(WebCommand.Load(origin + targetPath))
            }
            if (isLoginEnroll) {
                showToast(if (secure.upgraded) "扫码成功，$UPGRADED_TOAST，正在自动登录…" else "扫码成功，正在自动登录…")
            } else {
                showToast(if (secure.upgraded) "已自动配置服务器地址，$UPGRADED_TOAST" else "已自动配置服务器地址")
            }
        }
        return null
    }

    // ---- 生命周期 / 选线 ----

    /** 对照 iOS onSceneBecomeActive：冷启动 0ms 离线开壳（不预填可能失效的旧 LAN），后台切回自动恢复弱网连接。 */
    fun onForeground() {
        isInForeground = true
        val awayMs = enteredBackgroundAtMs?.let { now() - it } ?: 0L
        enteredBackgroundAtMs = null

        val livePath = pathWatcher.refreshCurrentPathSync()
        val curFingerprint = livePath.fingerprint
        val curSatisfied = livePath.isSatisfied
        val pathChangedWhileAway = lastObservedPathFingerprint.isNotEmpty() && curFingerprint.isNotEmpty() && curFingerprint != lastObservedPathFingerprint
        if (curFingerprint.isNotEmpty()) {
            lastObservedPathFingerprint = curFingerprint
        }
        lastPathSatisfied = curSatisfied

        PushManager.clearBadge(app)
        PushManager.refreshPermissionStatus(app)
        if (!config.hasAnyRoute) return
        if (config.offlineModeEnabled) {
            startBundleCheckLoop()
        }
        val s = _state.value
        val syncOrigin = s.activeOrigin ?: config.lastActiveOrigin
        if (config.liveActivityEnabled && syncOrigin != null) {
            scope.launch { AgentStatusNotifier.syncActiveFromServer(app, syncOrigin, force = false) }
        }

        if (!hasStartedInitialBoot) {
            hasStartedInitialBoot = true
            scope.launch {
                val initialPath = PushManager.consumeDeepLinkPath() ?: config.lastConversationPath ?: "/"
                dismissEndedStatusIfConversation(initialPath)
                if (config.offlineModeEnabled) {
                    ensureGatewayStartedAndRecoverIfNeeded()
                    migrateLegacyWebViewSessionIfNeeded()
                    if (bundleStore.hasActiveBundle && !SessionCookieStore.load().isNullOrEmpty() && gateway.port > 0) {
                        // 0ms 立即展示离线壳，不预填 lastActiveOrigin（防止切到 5G 后请求卡死在旧 LAN）
                        hasLoadedInitialPage = true
                        send(WebCommand.Load(gateway.url(initialPath)))
                        scope.launch {
                            evaluateAndConnect(forceSwitch = false, showToastOnSwitch = true)
                            checkOfflineBundleUpdate(force = false, autoApply = true)
                        }
                        return@launch
                    }
                }
                if (initialPath != "/") {
                    PushManager.handleNotificationIntent(Intent().putExtra(PushManager.EXTRA_DEEP_LINK, initialPath))
                }
                evaluateAndConnect(forceSwitch = false, showToastOnSwitch = true)
            }
            return
        }

        val longBackground = awayMs >= 60_000L
        val staleOnWake = hasLoadedInitialPage && config.offlineModeEnabled && (
            pathChangedWhileAway ||
                !curSatisfied ||
                longBackground ||
                (_state.value.activeOrigin != null && awayMs >= 5_000L && gateway.needsReconnectAfterBackground(awayMs))
            )
        if (staleOnWake) {
            gateway.prepareForRouteChange()
            needsReconnectRecovery = true
            shouldResetConnectionsOnRecovery = true
            if (longBackground || pathChangedWhileAway || !curSatisfied) {
                shouldForceFullResetOnRecovery = true
            }
        }

        scope.launch {
            val didRestartListener = if (config.offlineModeEnabled) {
                ensureGatewayStartedAndRecoverIfNeeded(
                    forceProbe = awayMs >= 5_000L || pathChangedWhileAway || (hasLoadedInitialPage && _state.value.activeOrigin == null),
                )
            } else {
                false
            }
            val cur = _state.value
            val shouldForceFull = longBackground || didRestartListener || pathChangedWhileAway || !curSatisfied
            val shouldRecover = hasLoadedInitialPage && (
                staleOnWake ||
                    shouldForceFull ||
                    (cur.activeOrigin != null && awayMs >= 5_000L && config.offlineModeEnabled && gateway.needsReconnectAfterBackground(awayMs))
                )
            if (shouldRecover) {
                needsReconnectRecovery = true
                shouldResetConnectionsOnRecovery = true
                if (shouldForceFull) {
                    shouldForceFullResetOnRecovery = true
                }
            }
            if (cur.activeOrigin != null && !cur.isOffline && !needsReconnectRecovery) {
                openPendingDeepLinkIfPossible()
                if (config.offlineModeEnabled) {
                    val shouldAutoApply = awayMs >= 10_000L
                    if (shouldAutoApply && bundleStore.pendingVersion != null) {
                        applyPendingBundleUpdate(preservePath = true, toast = "已自动更新到最新界面")
                    } else if (shouldAutoApply || now() - lastBundleCheckAtMs >= 15_000L) {
                        scope.launch { checkOfflineBundleUpdate(force = false, autoApply = shouldAutoApply) }
                    }
                }
                if (now() - lastRouteCheckAtMs < FOREGROUND_RECHECK_THROTTLE_MS && awayMs < 8_000L && !pathChangedWhileAway) return@launch
            }
            evaluateAndConnect(forceSwitch = pathChangedWhileAway, showToastOnSwitch = true)
        }
    }

    /** 对照 iOS onSceneWillBackground / onSceneEnteredBackground：记录退后台时间、停重试循环、同步状态通知。 */
    fun onBackground() {
        isInForeground = false
        enteredBackgroundAtMs = now()
        cancelReconnectRetryLoop()
        cancelBundleCheckLoop()
        if (!config.hasAnyRoute || !config.liveActivityEnabled) return
        val origin = _state.value.activeOrigin ?: return
        scope.launch { AgentStatusNotifier.syncActiveFromServer(app, origin, force = true) }
    }

    private fun startBundleCheckLoop() {
        if (!isInForeground || !config.offlineModeEnabled || !config.hasAnyRoute || bundleCheckLoopJob != null) return
        bundleCheckLoopJob = scope.launch {
            while (isActive && isInForeground) {
                delay(60_000L)
                if (!isActive || !isInForeground) break
                val cur = _state.value
                if (cur.activeOrigin != null && !cur.isOffline && !needsReconnectRecovery) {
                    checkOfflineBundleUpdate(force = false, autoApply = false)
                }
            }
        }.also { job ->
            job.invokeOnCompletion { if (bundleCheckLoopJob === job) bundleCheckLoopJob = null }
        }
    }

    private fun cancelBundleCheckLoop() {
        bundleCheckLoopJob?.cancel()
        bundleCheckLoopJob = null
    }

    private fun scheduleReconnectRetryLoop() {
        if (!isInForeground || !config.hasAnyRoute || reconnectRetryJob != null) return
        isReconnectingAfterWeakNet = true
        reconnectRetryJob = scope.launch {
            val delays = longArrayOf(1_500L, 3_000L, 5_000L, 8_000L, 12_000L)
            var attempt = 0
            while (true) {
                val ms = delays[minOf(attempt, delays.size - 1)]
                attempt += 1
                delay(ms)
                val s = _state.value
                if (!isInForeground || (s.activeOrigin != null && !needsReconnectRecovery)) break
                evaluateAndConnect(forceSwitch = false, showToastOnSwitch = true)
            }
            val s = _state.value
            reconnectRetryJob = null
            if (s.activeOrigin != null && !needsReconnectRecovery) {
                isReconnectingAfterWeakNet = false
            }
        }
    }

    private fun cancelReconnectRetryLoop() {
        reconnectRetryJob?.cancel()
        reconnectRetryJob = null
        isReconnectingAfterWeakNet = false
    }

    /** 对照 iOS evaluateAndConnect：并发测速 → 选线 → 热切上游（零重载、不丢草稿）→ 弱网恢复。 */
    suspend fun evaluateAndConnect(forceSwitch: Boolean, showToastOnSwitch: Boolean) {
        if (!config.hasAnyRoute) return
        if (_state.value.isRouting) {
            pendingRouteReeval = true
            if (forceSwitch) pendingForceSwitch = true
            return
        }
        _state.update { it.copy(isRouting = true) }
        try {
            var nextForceSwitch = forceSwitch
            repeat(3) {
                pendingRouteReeval = false
                pendingForceSwitch = false
                performEvaluateAndConnect(forceSwitch = nextForceSwitch, showToastOnSwitch = showToastOnSwitch)
                if (!pendingRouteReeval) return
                nextForceSwitch = pendingForceSwitch
            }
        } finally {
            _state.update { it.copy(isRouting = false) }
        }
    }

    private suspend fun performEvaluateAndConnect(forceSwitch: Boolean, showToastOnSwitch: Boolean) {
        if (config.offlineModeEnabled) {
            ensureGatewayStartedAndRecoverIfNeeded()
        }
        lastRouteCheckAtMs = now()
        val selection = NetworkRouter.findBestRoute(config, cellularOnly = pathWatcher.cellularOnly)
        val all = selection.results
        _state.update { it.copy(probeResults = all) }

        val target = selection.selected
        if (target == null) {
            val wasAlreadyRetrying = isReconnectingAfterWeakNet
            needsReconnectRecovery = true
            val active = _state.value.activeOrigin
            when {
                config.offlineModeEnabled && hasLoadedInitialPage && (active == null || gateway.activeUpstream == null) -> {
                    gateway.failAllWaiters()
                    if (!wasAlreadyRetrying) showToast("当前网络暂不可达，正在自动重试…")
                }
                !hasLoadedInitialPage && (!config.offlineModeEnabled || !bundleStore.hasActiveBundle) -> _state.update { it.copy(isOffline = true) }
                active == null -> _state.update { it.copy(isOffline = true) }
                else -> {
                    if (config.offlineModeEnabled && !gateway.hasActiveWebSocket) gateway.failAllWaiters()
                    if (!wasAlreadyRetrying) showToast("当前网络暂不可达，正在自动重试…")
                }
            }
            scheduleReconnectRetryLoop()
            return
        }

        val wasOffline = _state.value.isOffline
        val wasRecovering = needsReconnectRecovery || wasOffline
        val shouldReset = shouldResetConnectionsOnRecovery || wasOffline
        val forceFullReset = shouldForceFullResetOnRecovery
        _state.update { it.copy(isOffline = false) }
        needsReconnectRecovery = false
        shouldResetConnectionsOnRecovery = false
        shouldForceFullResetOnRecovery = false
        cancelReconnectRetryLoop()
        val current = _state.value.activeOrigin

        if (current == null || !hasLoadedInitialPage) {
            val alreadyShowingShell = config.offlineModeEnabled && hasLoadedInitialPage
            val pendingDirect = pendingDirectOnlinePath
            pendingDirectOnlinePath = null
            val deepLink = if (alreadyShowingShell) null else (PushManager.consumeDeepLinkPath() ?: pendingDirect ?: config.lastConversationPath ?: "/")
            if (deepLink != null) dismissEndedStatusIfConversation(deepLink)
            markActive(target.origin, target.kind, target.latencyMs)
            hasLoadedInitialPage = true
            if (config.offlineModeEnabled) {
                gateway.setUpstream(target.origin)
            }
            pushNativeBridgeState()
            if (!alreadyShowingShell && deepLink != null) {
                if (config.offlineModeEnabled && gateway.port > 0) {
                    send(WebCommand.Load(gateway.url(deepLink)))
                } else if (!config.offlineModeEnabled) {
                    seedSessionCookie(target.origin, SessionCookieStore.load())
                    send(WebCommand.Load(target.origin + deepLink))
                }
            } else if (alreadyShowingShell) {
                send(WebCommand.NotifyNetworkRecovered)
                scope.launch {
                    syncDiscoveredLANRoutes(target.origin)
                    registerPushIfPossible()
                    if (config.liveActivityEnabled) AgentStatusNotifier.syncActiveFromServer(app, target.origin, force = false)
                    openPendingDeepLinkIfPossible()
                }
            }
            if (showToastOnSwitch && target.latencyMs != null) {
                showToast("已连接${target.kind.displayName} · ${target.latencyMs}ms")
            }
            return
        }

        if (current.equals(target.origin, ignoreCase = true)) {
            _state.update { it.copy(activeKind = target.kind, activeLatencyMs = target.latencyMs) }
            val gatewayWasPrepared = config.offlineModeEnabled && gateway.activeUpstream == null
            if (config.offlineModeEnabled && !gateway.activeUpstream.equals(target.origin, ignoreCase = true)) {
                gateway.setUpstream(target.origin)
            }
            if (wasRecovering || gatewayWasPrepared) {
                if (config.offlineModeEnabled) {
                    if (gatewayWasPrepared) {
                        // Dead tunnels were already cleared before probing; parked waiters just unblocked.
                    } else if (shouldReset) {
                        if (forceFullReset) {
                            gateway.resetConnectionsForReconnect(minTaskAgeMs = 0L, includeStaticAssets = true, forceCloseWebSockets = true)
                        } else {
                            gateway.resetConnectionsForReconnect(minTaskAgeMs = 2_000L, includeStaticAssets = false, forceCloseWebSockets = false)
                        }
                        delay(40L)
                    } else {
                        gateway.notifyUpstreamRecovered()
                    }
                }
                send(WebCommand.NotifyNetworkRecovered)
                if (showToastOnSwitch && (shouldReset || gatewayWasPrepared) && target.latencyMs != null) {
                    showToast("已恢复连接${target.kind.displayName} · ${target.latencyMs}ms")
                }
            }
            pushNativeBridgeState()
            openPendingDeepLinkIfPossible()
            return
        }

        val currentStillAlive = all.firstOrNull { it.origin.equals(current, ignoreCase = true) }?.reachable ?: false
        val doSwitch = NetworkRouter.shouldSwitch(
            forceSwitch = forceSwitch,
            currentStillAlive = currentStillAlive,
            preferLAN = config.preferLAN,
            target = target,
            currentOrigin = current,
            currentKind = _state.value.activeKind,
        )
        if (doSwitch) {
            switchToRoute(target.origin, target.kind, target.latencyMs, currentStillAlive, showToastOnSwitch)
        } else {
            val gatewayWasPrepared = config.offlineModeEnabled && gateway.activeUpstream == null
            if (gatewayWasPrepared) {
                gateway.setUpstream(current)
            }
            if (wasRecovering || gatewayWasPrepared) {
                if (config.offlineModeEnabled) {
                    if (gatewayWasPrepared) {
                        // Parked waiters just unblocked on setUpstream(current).
                    } else if (shouldReset) {
                        if (forceFullReset) {
                            gateway.resetConnectionsForReconnect(minTaskAgeMs = 0L, includeStaticAssets = true, forceCloseWebSockets = true)
                        } else {
                            gateway.resetConnectionsForReconnect(minTaskAgeMs = 2_000L, includeStaticAssets = false, forceCloseWebSockets = false)
                        }
                        delay(40L)
                    } else {
                        gateway.notifyUpstreamRecovered()
                    }
                }
                send(WebCommand.NotifyNetworkRecovered)
                if (showToastOnSwitch && (shouldReset || gatewayWasPrepared)) {
                    showToast("已恢复连接${_state.value.activeKind.displayName}")
                }
            }
            openPendingDeepLinkIfPossible()
        }
    }

    /**
     * 对照 iOS switchToRoute：离线加速模式下直接在 LocalGateway 内热切换上游地址，
     * 零页面重载、零白屏、保留输入草稿；直连模式下使用免密交接或同步 Cookie 直连。
     */
    suspend fun switchToRoute(
        targetOrigin: String,
        kind: RouteKind,
        latencyMs: Int?,
        currentReachable: Boolean,
        showToast: Boolean,
    ) {
        val norm = ServerConfig.normalizeOrigin(targetOrigin) ?: return
        val prevOrigin = _state.value.activeOrigin
        val deepLink = PushManager.consumeDeepLinkPath()
        if (deepLink != null) dismissEndedStatusIfConversation(deepLink)

        markActive(norm, kind, latencyMs)
        if (config.offlineModeEnabled) {
            ensureGatewayStartedAndRecoverIfNeeded()
            val gatewayWasPrepared = gateway.activeUpstream == null
            gateway.switchUpstream(norm)
            pushNativeBridgeState()

            if (!hasLoadedInitialPage) {
                hasLoadedInitialPage = true
                if (gateway.port > 0) {
                    send(WebCommand.Load(gateway.url(deepLink ?: config.lastConversationPath ?: "/")))
                }
            } else {
                if (!gatewayWasPrepared) {
                    delay(40L)
                }
                send(WebCommand.NotifyNetworkRecovered)
                if (deepLink != null && gateway.port > 0) {
                    send(WebCommand.NavigateInPlace(deepLink, gateway.baseOrigin))
                }
            }
        } else {
            pushNativeBridgeState()
            val nextPath = deepLink ?: currentPagePath()
            if (!hasLoadedInitialPage) {
                hasLoadedInitialPage = true
                seedSessionCookie(norm, SessionCookieStore.load())
                send(WebCommand.Load(norm + nextPath))
            } else if (currentReachable && prevOrigin != null) {
                val url = NetworkRouter.resolveSwitchUrl(prevOrigin, norm, nextPath)
                if (url == norm + nextPath) {
                    seedSessionCookie(norm, SessionCookieStore.load())
                }
                send(WebCommand.Load(url))
            } else {
                seedSessionCookie(norm, SessionCookieStore.load())
                send(WebCommand.Load(norm + nextPath))
            }
        }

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

    /** 对照 iOS onPageLoaded：切勿用 127.0.0.1 覆盖 activeOrigin。 */
    fun onPageLoaded(url: String) {
        if (url == skipFinishedUrl) {
            skipFinishedUrl = null
            return
        }
        currentUrl = url
        failedMainUrl = null
        _state.update { it.copy(isOffline = false) }
        rememberConversation(url)

        if (NetworkRouter.pathOf(url).startsWith(AgyEndpoints.LOGIN)) {
            pendingAutoEnrollToken?.let { tok ->
                pendingAutoEnrollToken = null
                send(WebCommand.AutoSubmitEnrollment(tok))
            }
            return
        }

        val origin = _state.value.activeOrigin ?: return
        syncSessionFromWebView(origin)
        pushNativeBridgeState()
        scope.launch {
            syncDiscoveredLANRoutes(origin)
            registerPushIfPossible()
            if (config.liveActivityEnabled) AgentStatusNotifier.syncActiveFromServer(app, origin, force = false)
            openPendingDeepLinkIfPossible()
            if (config.offlineModeEnabled) {
                checkOfflineBundleUpdate(force = false)
            }
        }
    }

    /** SPA 内部跳转（history.pushState）也会回调这里：记住最后打开的对话。 */
    fun onUrlChanged(url: String) {
        if (NetworkRouter.originOf(url) == null) return
        currentUrl = url
        rememberConversation(url)
    }

    /** 对照 iOS onPageLoadFailed：当前线路加载失败→恢复网关并强制重新选线。 */
    fun onPageLoadFailed(url: String?, description: String?) {
        if (url != null && NetworkRouter.originOf(url) == null) return
        failedMainUrl = url ?: currentUrl ?: lastRequestedUrl
        skipFinishedUrl = url
        if (!config.hasAnyRoute) return
        scope.launch {
            if (config.offlineModeEnabled) {
                ensureGatewayStartedAndRecoverIfNeeded(forceProbe = true)
            }
            evaluateAndConnect(forceSwitch = true, showToastOnSwitch = true)
        }
    }

    /** 对照 iOS openPendingDeepLinkIfPossible：在本地回环页面内原地跳转深链。 */
    fun openPendingDeepLinkIfPossible() {
        val fallback = if (config.offlineModeEnabled && gateway.port > 0) {
            gateway.baseOrigin
        } else {
            _state.value.activeOrigin ?: return
        }
        val path = PushManager.consumeDeepLinkPath() ?: return
        dismissEndedStatusIfConversation(path)
        send(WebCommand.NavigateInPlace(path, fallback))
    }

    fun setOfflineModeEnabled(enabled: Boolean) {
        if (enabled == config.offlineModeEnabled) return
        updateConfig { it.copy(offlineModeEnabled = enabled) }
        refreshOfflineCacheStats()
        scope.launch {
            val targetPath = currentPagePath()
            val origin = _state.value.activeOrigin
            if (enabled) {
                if (origin != null) syncSessionFromWebView(origin)
                ensureGatewayStartedAndRecoverIfNeeded()
                startBundleCheckLoop()
                if (origin != null && gateway.port > 0) {
                    gateway.setUpstream(origin)
                    hasLoadedInitialPage = true
                    send(WebCommand.Load(gateway.url(targetPath)))
                    pushNativeBridgeState()
                    scope.launch { checkOfflineBundleUpdate(force = false, autoApply = true) }
                } else {
                    evaluateAndConnect(forceSwitch = true, showToastOnSwitch = true)
                }
                showToast("已开启离线加速")
            } else {
                cancelBundleCheckLoop()
                withContext(Dispatchers.IO) { gateway.stop() }
                pendingDirectOnlinePath = targetPath
                hasLoadedInitialPage = false
                _state.update { it.copy(gatewayBaseOrigin = null, activeOrigin = null) }
                pathWatcher.refreshCurrentPathSync()
                showToast("已切换为直连在线网页")
                evaluateAndConnect(forceSwitch = true, showToastOnSwitch = false)
            }
        }
    }

    private fun syncSessionFromWebView(origin: String) {
        val raw = try { CookieManager.getInstance().getCookie(origin) } catch (_: Throwable) { null }
        val token = PushHttp.extractCookie(raw, PushHttp.SESSION_COOKIE)
        if (!token.isNullOrEmpty()) {
            SessionCookieStore.save(token)
        }
    }

    private fun seedSessionCookie(origin: String, token: String?) {
        val clean = token?.trim().orEmpty()
        if (clean.isEmpty()) return
        val secure = if (origin.lowercase().startsWith("https://")) "; Secure" else ""
        try {
            val cm = CookieManager.getInstance()
            cm.setCookie(origin, "${PushHttp.SESSION_COOKIE}=$clean; Path=/; HttpOnly; SameSite=Lax$secure")
            cm.flush()
        } catch (_: Throwable) {
            // ignore
        }
    }

    // ---- 离线前端缓存管理（对照 iOS checkOfflineBundleUpdate / applyPendingBundleUpdate / clearOfflineBundleCache） ----

    fun refreshOfflineCacheStats() {
        val active = bundleStore.activeVersion
        val pending = bundleStore.pendingVersion
        val size = bundleStore.diskUsageBytes()
        _state.update {
            it.copy(
                offlineBundleVersion = active,
                offlineBundleSizeBytes = size,
                pendingUpdateVersion = pending,
                showPendingUpdateBanner = config.offlineModeEnabled && pending != null && pending != dismissedPendingVersion,
            )
        }
    }

    suspend fun checkOfflineBundleUpdate(force: Boolean, autoApply: Boolean = false) {
        if (!config.offlineModeEnabled) return
        val upstream = _state.value.activeOrigin ?: gateway.activeUpstream ?: return
        val session = SessionCookieStore.load()?.takeIf { it.isNotEmpty() } ?: return
        if (!force && now() - lastBundleCheckAtMs < 15_000L) return
        if (_state.value.isCheckingBundleUpdate) return
        _state.update { it.copy(isCheckingBundleUpdate = true) }
        lastBundleCheckAtMs = now()
        try {
            val result = bundleStore.syncIfNeeded(upstream, session)
            refreshOfflineCacheStats()
            when (result) {
                is BundleSyncResult.InstalledFirstTime -> {
                    pushNativeBridgeState()
                    if (force) showToast("离线界面已缓存完成")
                }
                BundleSyncResult.CsrfUpdated -> if (force) showToast("已是最新界面版本")
                is BundleSyncResult.UpdateReady -> {
                    if (dismissedPendingVersion != result.version || force || autoApply) {
                        dismissedPendingVersion = null
                    }
                    refreshOfflineCacheStats()
                    if (autoApply || force) {
                        applyPendingBundleUpdate(preservePath = true, toast = "已自动更新到最新界面")
                    }
                }
                BundleSyncResult.UpToDate -> if (force) showToast("已是最新界面版本")
                BundleSyncResult.UnsupportedServer -> if (force) showToast("电脑端 agy-server 需升级以支持离线缓存")
                BundleSyncResult.Unauthorized -> if (force) showToast("请先登录后再检查更新")
                is BundleSyncResult.Failed -> if (force) showToast("检查更新失败：${result.reason}")
            }
        } finally {
            _state.update { it.copy(isCheckingBundleUpdate = false) }
            refreshOfflineCacheStats()
        }
    }

    fun applyPendingBundleUpdate(preservePath: Boolean = true, toast: String? = null) {
        if (bundleStore.activatePendingVersion()) {
            dismissedPendingVersion = null
            refreshOfflineCacheStats()
            pushNativeBridgeState()
            if (gateway.port > 0) {
                val curPath = if (preservePath) NetworkRouter.pathOf(currentUrl) else "/"
                val targetPath = if (curPath.isNotEmpty() && curPath.startsWith("/") && !curPath.startsWith(AgyEndpoints.LOGIN)) curPath else "/"
                send(WebCommand.Load(gateway.url(targetPath)))
            }
            showToast(toast ?: "已切换到新版本界面")
        }
    }

    fun dismissPendingUpdateBanner() {
        dismissedPendingVersion = _state.value.pendingUpdateVersion
        refreshOfflineCacheStats()
    }

    fun clearOfflineBundleCache() {
        bundleStore.clearAll()
        dismissedPendingVersion = null
        refreshOfflineCacheStats()
        pushNativeBridgeState()
        showToast("已清理离线界面缓存")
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
            lastApnsReady = false
            lastApnsHint = ""
            pushNativeBridgeState()
            return
        }
        val token = PushManager.state.value.token ?: PushManager.fetchToken()
        if (token.isNullOrEmpty()) {
            val hint = when {
                !PushManager.isFirebaseAvailable -> "此安装包未内置 Firebase 配置（google-services.json），暂不支持原生推送。"
                !PushManager.state.value.permissionGranted -> "请在系统「设置 → 应用 → Antigravity → 通知」中允许通知。"
                else -> "正在获取推送令牌，稍后会自动激活。"
            }
            lastApnsReady = false
            lastApnsHint = hint
            pushNativeBridgeState()
            return
        }
        val res = PushManager.registerWithServer(origin, token, deviceLabel())
        if (res.ok) {
            if (res.configured) {
                lastApnsReady = true
                lastApnsHint = ""
            } else {
                lastApnsReady = false
                lastApnsHint = "设备已登记，请在 Mac 端配置 FCM 服务账号（见 docs/android-fcm-push.md）后重启 agy-server 即可开启原生推送。"
            }
            pushNativeBridgeState()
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
                lastApnsReady = false
                lastApnsHint = ""
                pushNativeBridgeState()
                showToast("已关闭本机推送通知")
            }
        }
    }

    private fun pushNativeBridgeState() {
        val s = _state.value
        send(
            WebCommand.SyncBridgeState(
                NativeBridge.State(
                    apnsEnabled = config.pushEnabled,
                    apnsReady = if (config.pushEnabled) lastApnsReady else false,
                    apnsHint = if (config.pushEnabled) lastApnsHint else "",
                    activeOrigin = s.activeOrigin.orEmpty(),
                    activeKind = s.activeKind.wireName,
                    activeLatencyMs = s.activeLatencyMs,
                    offlineVersion = if (config.offlineModeEnabled) bundleStore.activeVersion.orEmpty() else "",
                ),
            ),
        )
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
        updateConfig { c ->
            val nextLans = if (c.lanURLs.none { it.equals(norm, ignoreCase = true) }) c.lanURLs + norm else c.lanURLs
            val nextManual = if (c.manualLANURLs.none { it.equals(norm, ignoreCase = true) }) c.manualLANURLs + norm else c.manualLANURLs
            c.copy(lanURLs = nextLans, manualLANURLs = nextManual)
        }
        if (secure.upgraded) showToast(UPGRADED_TOAST)
        return true
    }

    fun removeLANURL(origin: String) {
        updateConfig { c ->
            c.copy(
                lanURLs = c.lanURLs.filterNot { it.equals(origin, ignoreCase = true) },
                manualLANURLs = c.manualLANURLs.filterNot { it.equals(origin, ignoreCase = true) },
            )
        }
        _state.update { s ->
            s.copy(probeResults = s.probeResults.filterNot { it.origin.equals(origin, ignoreCase = true) })
        }
    }

    /** 当前测速已确认不可达、且非活跃/非 HTTPS 的临时局域网 IP（至少保留 1 条兜底线路）。 */
    fun pruneableUnreachableLANOrigins(ui: AppUiState = _state.value): List<String> {
        val unreachableSet = ui.probeResults
            .filter { it.kind == RouteKind.LAN && !it.reachable }
            .map { it.origin.lowercase() }
            .toSet()
        if (unreachableSet.isEmpty()) return emptyList()
        val activeLower = ui.activeOrigin?.lowercase()
        val candidates = ui.config.lanURLs.filter { u ->
            val lower = u.lowercase()
            unreachableSet.contains(lower) &&
                !lower.startsWith("https://") &&
                lower != activeLower
        }
        val remaining = (if (ui.config.publicURL.isEmpty()) 0 else 1) + (ui.config.lanURLs.size - candidates.size)
        return if (remaining > 0) candidates else emptyList()
    }

    fun pruneUnreachableLANURLs(): Int {
        val toRemove = pruneableUnreachableLANOrigins()
        if (toRemove.isEmpty()) return 0
        val removeSet = toRemove.map { it.lowercase() }.toSet()
        updateConfig { c ->
            c.copy(
                lanURLs = c.lanURLs.filterNot { removeSet.contains(it.lowercase()) },
                manualLANURLs = c.manualLANURLs.filterNot { removeSet.contains(it.lowercase()) },
            )
        }
        _state.update { s ->
            s.copy(probeResults = s.probeResults.filterNot { removeSet.contains(it.origin.lowercase()) })
        }
        showToast("已清理 ${toRemove.size} 个不可达局域网地址")
        return toRemove.size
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
        val merged = NetworkRouter.mergeDiscoveredRoutes(config, discovered, activeOrigin = _state.value.activeOrigin) ?: return
        updateConfig { c -> c.copy(publicURL = merged.publicURL, lanURLs = merged.lanURLs) }
        val validSet = merged.allOrigins.map { it.origin.lowercase() }.toSet()
        _state.update { s ->
            s.copy(probeResults = s.probeResults.filter { validSet.contains(it.origin.lowercase()) })
        }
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
