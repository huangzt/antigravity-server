package com.antigravity.mobile.push

import android.app.Activity
import android.content.Context
import android.content.Intent
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.model.AgyEndpoints
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** 原生操作的通用结果（测试推送、测试状态通知等），对照 iOS 的 (ok: Bool, message: String)。 */
data class NativeResult(val ok: Boolean, val message: String)

/**
 * FCM 推送。对照 ios-app/Sources/Services/AppDelegate.swift 的 PushCoordinator / AppDelegate，
 * 以及 WebViewContainer.swift 的 registerAPNS / unregisterAPNS / sendTestPush。
 *
 * 约定：
 * - 没有 google-services.json 时 BuildConfig.HAS_FIREBASE_CONFIG = false，所有 FCM 调用必须安全降级（不崩溃）。
 * - 通知 data 里的深链字段名为 "url"（与 iOS userInfo["url"] 一致），点击通知后由 MainActivity 把 Intent 交给
 *   handleNotificationIntent()，路径存入 pendingDeepLinkPath，再由 AppViewModel 在页面就绪后 consume。
 *
 * 所有方法都是桩：TODO(push) 实现。
 */
object PushManager {
    /** 普通提醒通知渠道 id，与 Manifest 里 default_notification_channel_id 一致。 */
    const val CHANNEL_ALERTS = "agy_alerts"
    /** 通知/Intent extras 里的深链字段名。 */
    const val EXTRA_DEEP_LINK = "url"
    const val REQUEST_CODE_POST_NOTIFICATIONS = 1001

    data class PushState(
        val token: String? = null,
        val permissionGranted: Boolean = false,
        val registrationError: String? = null,
        /** 服务端是否已配置 FCM 发送能力；null = 未知。对照 iOS serverAPNSConfigured。 */
        val serverConfigured: Boolean? = null,
    )

    /** 对照 iOS registerAPNS 返回值 (ok, configured, error)。 */
    data class RegisterResult(val ok: Boolean, val configured: Boolean, val error: String?)

    private val _state = MutableStateFlow(PushState())
    val state: StateFlow<PushState> = _state.asStateFlow()

    private val _pendingDeepLinkPath = MutableStateFlow<String?>(null)
    val pendingDeepLinkPath: StateFlow<String?> = _pendingDeepLinkPath.asStateFlow()

    val isFirebaseAvailable: Boolean
        get() = BuildConfig.HAS_FIREBASE_CONFIG

    /** Application.onCreate 调用：建通知渠道、刷新权限状态。 */
    fun init(context: Context) {
        // TODO(push)
    }

    fun refreshPermissionStatus(context: Context) {
        // TODO(push): NotificationManagerCompat.areNotificationsEnabled()
    }

    /** Android 13+ 申请 POST_NOTIFICATIONS；结果在 Activity.onRequestPermissionsResult 里回调 refreshPermissionStatus。 */
    fun requestPermissionIfNeeded(activity: Activity) {
        // TODO(push)
    }

    /** 取 FCM token；Firebase 不可用或失败返回 null。 */
    suspend fun fetchToken(): String? {
        // TODO(push): FirebaseMessaging.getInstance().token
        return null
    }

    /** AgyFirebaseMessagingService.onNewToken 回调。 */
    fun onNewToken(token: String) {
        _state.value = _state.value.copy(token = token, registrationError = null)
        // TODO(push): 通知 AppViewModel 重新上报
    }

    /** 把 token 上报到 origin 的服务端。label 为设备名。 */
    suspend fun registerWithServer(origin: String, token: String, label: String): RegisterResult {
        // TODO(push)
        return RegisterResult(ok = false, configured = false, error = "not implemented")
    }

    suspend fun unregisterFromServer(origin: String, token: String): Boolean {
        // TODO(push)
        return false
    }

    suspend fun sendTestPush(origin: String, token: String?): NativeResult {
        // TODO(push)
        return NativeResult(ok = false, message = "not implemented")
    }

    /** 处理点击通知打开的 Intent；识别到深链返回 true 并写入 pendingDeepLinkPath。 */
    fun handleNotificationIntent(intent: Intent?): Boolean {
        val path = sanitizeDeepLinkPath(intent?.getStringExtra(EXTRA_DEEP_LINK)) ?: return false
        _pendingDeepLinkPath.value = path
        return true
    }

    /** 只接受站内相对路径，拒绝 //host 与 /__agy/ 内部路径（与 iOS AppDelegate 规则一致）。 */
    fun sanitizeDeepLinkPath(raw: String?): String? {
        val p = raw?.trim().orEmpty()
        if (!p.startsWith("/") || p.startsWith("//") || p.startsWith(AgyEndpoints.INTERNAL_PREFIX)) return null
        return p
    }

    fun consumeDeepLinkPath(): String? {
        val p = _pendingDeepLinkPath.value
        _pendingDeepLinkPath.value = null
        return p
    }

    /** 回到前台时清角标（Android 上即取消本 App 的提醒通知）。 */
    fun clearBadge(context: Context) {
        // TODO(push)
    }
}
