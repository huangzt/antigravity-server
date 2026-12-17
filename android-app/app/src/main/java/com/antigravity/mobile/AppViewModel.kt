package com.antigravity.mobile

import android.app.Application
import android.net.Uri
import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.model.RouteProbeResult
import com.antigravity.mobile.model.ServerConfig
import com.antigravity.mobile.web.NativeBridge
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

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
 *
 * 负责人标记：TODO(router) 选线/切换，TODO(push) 推送，TODO(webshell) 页面回调，TODO(ui) 设置与引导页。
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

    fun updateConfig(transform: (ServerConfig) -> ServerConfig) {
        val next = transform(config)
        next.save(app)
        _state.update { it.copy(config = next) }
    }

    fun send(command: WebCommand) {
        _webCommands.trySend(command)
    }

    /** 冷启动时 WebView 首先加载的 URL；没有任何地址时返回 null（应进入 Onboarding）。 */
    fun initialUrl(): String? {
        val origin = config.lastActiveOrigin ?: config.allOrigins.firstOrNull()?.origin ?: return null
        return origin + (config.lastConversationPath ?: "/")
    }

    // ---- 引导 / 扫码（TODO(ui)） ----

    fun saveInitialSetup(publicRaw: String, lanRaw: String) {
        // TODO(ui): 对照 iOS 的校验与提示；保存后触发 evaluateAndConnect
        val pub = ServerConfig.normalizeOrigin(publicRaw).orEmpty()
        val lans = lanRaw.split(',', '\n', ' ').mapNotNull { ServerConfig.normalizeOrigin(it) }.distinct()
        updateConfig { it.copy(publicURL = pub, lanURLs = lans) }
    }

    /** 处理扫码结果；成功返回 null，失败返回给用户看的错误信息。对照 iOS handleScannedQR。 */
    fun handleScannedQR(raw: String): String? {
        // TODO(ui): 解析 origin / /__agy/login?t= 注册链接，必要时 send(AutoSubmitEnrollment)
        return "扫码功能尚未实现"
    }

    // ---- 生命周期 / 选线（TODO(router)） ----

    /** 对照 iOS onSceneBecomeActive：清角标、按节流重新测速。 */
    fun onForeground() {
        // TODO(router): scope.launch { evaluateAndConnect(forceSwitch = false, showToastOnSwitch = true) }
        // TODO(push): PushManager.clearBadge(app)
    }

    fun onBackground() {
        // TODO(router)
    }

    suspend fun evaluateAndConnect(forceSwitch: Boolean, showToastOnSwitch: Boolean) {
        // TODO(router): NetworkRouter.findBestRoute → 必要时 switchToRoute；同步局域网地址
    }

    suspend fun switchToRoute(
        targetOrigin: String,
        kind: RouteKind,
        latencyMs: Int?,
        currentReachable: Boolean,
        showToast: Boolean,
    ) {
        // TODO(router): NetworkRouter.resolveSwitchUrl → send(WebCommand.Load(url))；更新 activeOrigin / lastActiveOrigin
    }

    /** 网页里 __agyNativeApp.switchRoute(origin) 或设置页手动切线。 */
    fun requestSwitchRoute(origin: String) {
        val norm = ServerConfig.normalizeOrigin(origin) ?: return
        scope.launch {
            switchToRoute(norm, config.routeKind(norm), latencyMs = null, currentReachable = true, showToast = true)
        }
    }

    // ---- WebView 回调（TODO(webshell)） ----

    fun onPageLoaded(url: String) {
        currentUrl = url
        // TODO(webshell): 更新 activeOrigin / lastConversationPath；登录页检测；registerPushIfPossible；同步桥状态
    }

    /** SPA 内部跳转（history.pushState）也会回调这里。 */
    fun onUrlChanged(url: String) {
        currentUrl = url
        // TODO(webshell): 记录 lastConversationPath（/c/<id>）
    }

    fun onPageLoadFailed(url: String?, description: String?) {
        // TODO(router): 加载失败时触发重新选线 / 标记 isOffline
    }

    fun openPendingDeepLinkIfPossible() {
        // TODO(push): PushManager.consumeDeepLinkPath() → send(NavigateInPlace)
    }

    fun handleIncomingUri(uri: Uri) {
        // TODO(webshell): 对照 iOS handleIncomingURL（/c/<id> 深链）
    }

    // ---- 推送 / 状态通知（TODO(push)） ----

    suspend fun registerPushIfPossible() {
        // TODO(push): PushManager.fetchToken + registerWithServer，结果经 send(SyncBridgeState) 回写网页
    }

    fun setPushEnabled(enabled: Boolean) {
        updateConfig { it.copy(pushEnabled = enabled) }
        // TODO(push): 注册 / 注销
    }

    fun sendTestPush() {
        // TODO(push)
    }

    fun setLiveActivityEnabled(enabled: Boolean) {
        updateConfig { it.copy(liveActivityEnabled = enabled) }
        // TODO(push): AgentStatusNotifier 开关
    }

    fun sendTestAgentStatus() {
        // TODO(push)
    }

    // ---- 设置页地址管理（TODO(ui)：改完后应触发重新选线） ----

    fun updatePublicURL(raw: String) {
        updateConfig { it.copy(publicURL = ServerConfig.normalizeOrigin(raw).orEmpty()) }
    }

    fun addLANURL(raw: String): Boolean {
        val norm = ServerConfig.normalizeOrigin(raw) ?: return false
        if (config.lanURLs.any { it.equals(norm, ignoreCase = true) }) return false
        updateConfig { it.copy(lanURLs = it.lanURLs + norm) }
        return true
    }

    fun removeLANURL(origin: String) {
        updateConfig { c -> c.copy(lanURLs = c.lanURLs.filterNot { it.equals(origin, ignoreCase = true) }) }
    }

    fun setPreferLAN(prefer: Boolean) {
        updateConfig { it.copy(preferLAN = prefer) }
    }

    // ---- Toast ----

    fun showToast(message: String) {
        _state.update { it.copy(toastMessage = message) }
    }

    fun clearToast() {
        _state.update { it.copy(toastMessage = null) }
    }
}
