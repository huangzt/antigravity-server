package com.antigravity.mobile.push

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Build
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.R
import com.antigravity.mobile.model.AgyEndpoints
import com.antigravity.mobile.model.ServerConfig
import com.antigravity.mobile.web.MainActivity
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject
import java.net.URLDecoder
import kotlin.coroutines.resume

/** 原生操作的通用结果（测试推送、测试状态通知等），对照 iOS 的 (ok: Bool, message: String)。 */
data class NativeResult(val ok: Boolean, val message: String)

/**
 * FCM 推送。对照 ios-app/Sources/Services/AppDelegate.swift 的 PushCoordinator / AppDelegate，
 * 以及 WebViewContainer.swift 的 registerAPNS / unregisterAPNS / sendTestPush。
 *
 * 约定：
 * - 没有 google-services.json 时 BuildConfig.HAS_FIREBASE_CONFIG = false，所有 FCM 调用安全降级（不崩溃），
 *   state.registrationError 给出提示。
 * - 通知 data 里的深链字段名为 "url"（与 iOS userInfo["url"] 一致），点击通知后由 MainActivity 把 Intent 交给
 *   handleNotificationIntent()，路径存入 pendingDeepLinkPath，再由 AppViewModel 在页面就绪后 consume。
 * - 接口约定见看板 #4：鉴权只带 agy_session cookie，不带 Origin。
 */
object PushManager {
    /** 普通提醒通知渠道 id，与 Manifest 里 default_notification_channel_id 一致。 */
    const val CHANNEL_ALERTS = "agy_alerts"
    /** 高重要性提醒渠道（interruptionLevel=time-sensitive：等待批准、出错）。 */
    const val CHANNEL_ALERTS_URGENT = "agy_alerts_urgent"
    /** 通知/Intent extras 里的深链字段名。 */
    const val EXTRA_DEEP_LINK = "url"
    /** 点击通知打开 MainActivity 时的 Intent action。 */
    const val ACTION_OPEN_FROM_NOTIFICATION = "com.antigravity.mobile.action.OPEN_FROM_NOTIFICATION"
    const val REQUEST_CODE_POST_NOTIFICATIONS = 1001

    const val MSG_FIREBASE_UNAVAILABLE = "这个安装包没有配置推送服务（缺少 google-services.json），暂时收不到手机通知"
    const val MSG_NOTIFICATIONS_DISABLED = "请先在系统设置里允许 Antigravity 发送通知"

    internal const val ALERT_TAG_PREFIX = "agy-alert:"
    internal const val ALERT_NOTIFICATION_ID = 0x5A41
    private const val MAX_DEEP_LINK_LENGTH = 2048
    private const val TOKEN_TIMEOUT_MS = 15_000L
    private const val PREFS = "agy_push"
    private const val KEY_LAST_ORIGIN = "last_registered_origin"
    private const val KEY_LAST_TOKEN = "last_registered_token"
    private const val LOG = "PushManager"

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

    @Volatile
    private var appContext: Context? = null
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** 编译时带了 google-services.json，并且 Firebase 已经（或能够）初始化。 */
    val isFirebaseAvailable: Boolean
        get() = BuildConfig.HAS_FIREBASE_CONFIG && ensureFirebase()

    /** Application.onCreate 调用：建通知渠道、刷新权限状态、检查 Firebase。 */
    fun init(context: Context) {
        val ctx = context.applicationContext
        appContext = ctx
        ensureAlertChannels(ctx)
        refreshPermissionStatus(ctx)
        if (!isFirebaseAvailable) {
            _state.update { it.copy(registrationError = MSG_FIREBASE_UNAVAILABLE) }
        }
    }

    fun refreshPermissionStatus(context: Context) {
        val granted = notificationsAllowed(context)
        _state.update { it.copy(permissionGranted = granted) }
    }

    /** Android 13+ 申请 POST_NOTIFICATIONS；用户回到页面（onResume）时 AgentStatusNotifier 会自动刷新权限状态。 */
    fun requestPermissionIfNeeded(activity: Activity) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(activity, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            val cfg = ServerConfig.load(activity)
            if (cfg.pushEnabled || cfg.liveActivityEnabled) {
                activity.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQUEST_CODE_POST_NOTIFICATIONS)
            }
        }
        refreshPermissionStatus(activity)
    }

    /** 取 FCM token；Firebase 不可用或失败返回 null，并在 state.registrationError 里说明原因。 */
    suspend fun fetchToken(): String? {
        if (!isFirebaseAvailable) {
            _state.update { it.copy(registrationError = MSG_FIREBASE_UNAVAILABLE) }
            return null
        }
        var failure: String? = null
        val token = try {
            withTimeoutOrNull(TOKEN_TIMEOUT_MS) {
                suspendCancellableCoroutine<String?> { cont ->
                    FirebaseMessaging.getInstance().token.addOnCompleteListener { task ->
                        if (task.isSuccessful) {
                            cont.resume(task.result)
                        } else {
                            failure = task.exception?.message
                            cont.resume(null)
                        }
                    }
                }
            }
        } catch (t: Throwable) {
            failure = t.message ?: t.javaClass.simpleName
            null
        }
        if (token.isNullOrEmpty()) {
            val msg = "暂时拿不到推送凭证，请确认手机能访问 Google 服务后重试" +
                (failure?.let { "（$it）" } ?: "")
            _state.update { it.copy(registrationError = msg) }
            return null
        }
        _state.update { it.copy(token = token, registrationError = null) }
        return token
    }

    /** AgyFirebaseMessagingService.onNewToken 回调：记下新 token，并向上次注册过的服务器重新上报（服务端按 token 去重）。 */
    fun onNewToken(token: String) {
        _state.update { it.copy(token = token, registrationError = null) }
        val ctx = appContext ?: return
        val cfg = runCatching { ServerConfig.load(ctx) }.getOrNull() ?: return
        if (!cfg.pushEnabled) return
        val origin = prefs(ctx).getString(KEY_LAST_ORIGIN, null)
            ?: cfg.lastActiveOrigin
            ?: cfg.allOrigins.firstOrNull()?.origin
            ?: return
        scope.launch { registerWithServer(origin, token, defaultDeviceLabel()) }
    }

    /** 把 token 上报到 origin 的服务端（POST /__agy/api/push/fcm/register）。label 为设备名。 */
    suspend fun registerWithServer(origin: String, token: String, label: String): RegisterResult {
        val body = JSONObject()
            .put("token", token)
            .put("label", label.ifBlank { defaultDeviceLabel() }.take(64))
            .put("platform", "android")
        val resp = PushHttp.postJson(origin, AgyEndpoints.FCM_REGISTER, body)
        val json = resp.json()
        if (resp.isSuccess && json?.optBoolean("ok", false) == true) {
            val configured = json.optBoolean("fcmConfigured", false)
            _state.update { it.copy(token = token, serverConfigured = configured, registrationError = null) }
            appContext?.let { ctx ->
                prefs(ctx).edit().putString(KEY_LAST_ORIGIN, origin).putString(KEY_LAST_TOKEN, token).apply()
            }
            return RegisterResult(ok = true, configured = configured, error = null)
        }
        val msg = PushHttp.describeFailure(resp, "通知登记失败")
        _state.update { it.copy(registrationError = msg) }
        return RegisterResult(ok = false, configured = false, error = msg)
    }

    suspend fun unregisterFromServer(origin: String, token: String): Boolean {
        val resp = PushHttp.postJson(origin, AgyEndpoints.FCM_UNREGISTER, JSONObject().put("token", token))
        val ok = resp.isSuccess && resp.json()?.optBoolean("ok", false) == true
        if (ok) {
            appContext?.let { ctx ->
                val p = prefs(ctx)
                if (p.getString(KEY_LAST_TOKEN, null) == token) {
                    p.edit().remove(KEY_LAST_ORIGIN).remove(KEY_LAST_TOKEN).apply()
                }
            }
        }
        return ok
    }

    /** POST /__agy/api/push/fcm/test。token 为空时服务端群发给所有安卓设备。 */
    suspend fun sendTestPush(origin: String, token: String?): NativeResult {
        appContext?.let { ctx ->
            refreshPermissionStatus(ctx)
            if (!notificationsAllowed(ctx)) return NativeResult(false, MSG_NOTIFICATIONS_DISABLED)
        }
        if (!isFirebaseAvailable) return NativeResult(false, MSG_FIREBASE_UNAVAILABLE)
        val body = JSONObject()
        token?.takeIf { it.isNotBlank() }?.let { body.put("token", it) }
        val resp = PushHttp.postJson(origin, AgyEndpoints.FCM_TEST, body)
        val json = resp.json()
        if (resp.isSuccess && json?.optBoolean("ok", false) == true) {
            val sent = json.optInt("sent", 0)
            return if (sent > 0) {
                NativeResult(true, "测试通知已发出，几秒内就会收到")
            } else {
                NativeResult(false, "服务器上还没有登记这台手机，请先打开通知开关")
            }
        }
        return NativeResult(false, PushHttp.describeFailure(resp, "测试通知发送失败"))
    }

    /** 处理点击通知打开的 Intent；识别到深链返回 true 并写入 pendingDeepLinkPath。 */
    fun handleNotificationIntent(intent: Intent?): Boolean {
        val raw = intent?.getStringExtra(EXTRA_DEEP_LINK) ?: return false
        // 处理过就移除，避免 Activity 重建时重复跳转
        intent.removeExtra(EXTRA_DEEP_LINK)
        val path = sanitizeDeepLinkPath(raw) ?: return false
        _pendingDeepLinkPath.value = path
        return true
    }

    /**
     * 只接受站内相对路径（与 iOS AppDelegate 规则一致）：必须以 / 开头，拒绝 //host 与 /__agy/ 内部路径。
     * 另外拒绝：反斜杠（/\\host 会被浏览器当成 //host）、空白和控制字符、.. 路径穿越、
     * 百分号编码后才是内部路径的写法（/%5F%5Fagy/），以及超长路径。
     */
    fun sanitizeDeepLinkPath(raw: String?): String? {
        val p = raw?.trim().orEmpty()
        if (!p.startsWith("/") || p.startsWith("//") || p.startsWith(AgyEndpoints.INTERNAL_PREFIX)) return null
        if (p.length > MAX_DEEP_LINK_LENGTH) return null
        if (p.any { it == '\\' || it.isWhitespace() || it.isISOControl() }) return null
        val pathPart = p.substringBefore('#').substringBefore('?')
        val decoded = try { URLDecoder.decode(pathPart.replace("+", "%2B"), "UTF-8") } catch (_: Exception) { return null }
        if (decoded.startsWith("//") || decoded.any { it == '\\' || it.isISOControl() }) return null
        if (decoded.lowercase().startsWith(AgyEndpoints.INTERNAL_PREFIX)) return null
        if (decoded.split('/').any { it == ".." || it == "." }) return null
        return p
    }

    fun consumeDeepLinkPath(): String? {
        val p = _pendingDeepLinkPath.value
        _pendingDeepLinkPath.value = null
        return p
    }

    /** 回到前台时清角标：Android 的角标/圆点来自未读通知，所以撤掉本 App 发出的提醒通知（不动常驻状态通知）。 */
    fun clearBadge(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return
        try {
            nm.activeNotifications
                .filter { it.id == ALERT_NOTIFICATION_ID && it.tag?.startsWith(ALERT_TAG_PREFIX) == true }
                .forEach { nm.cancel(it.tag, it.id) }
        } catch (t: Throwable) {
            Log.w(LOG, "clearBadge failed: ${t.message}")
        }
    }

    // ---------------------------------------------------------------- 提醒通知（type=alert）

    /** FCM 里非状态类的消息：解析成提醒通知并弹出；不是提醒返回 false。 */
    fun showAlertFromPush(context: Context, data: Map<String, String>): Boolean {
        val alert = PushPayload.parse(data) as? PushPayload.Alert ?: return false
        showAlert(context, alert)
        return true
    }

    @SuppressLint("MissingPermission")
    fun showAlert(context: Context, alert: PushPayload.Alert) {
        val ctx = context.applicationContext
        if (!notificationsAllowed(ctx)) return
        ensureAlertChannels(ctx)
        val channel = if (alert.timeSensitive) CHANNEL_ALERTS_URGENT else CHANNEL_ALERTS
        val tag = ALERT_TAG_PREFIX + alert.tag
        val color = when (alert.status) {
            AgentStatusNotifier.Status.WAITING_APPROVAL -> AgentStatusContent.COLOR_AMBER
            AgentStatusNotifier.Status.FAILED -> AgentStatusContent.COLOR_RED
            AgentStatusNotifier.Status.COMPLETED -> AgentStatusContent.COLOR_GREEN
            else -> AgentStatusContent.COLOR_INDIGO
        }
        val builder = NotificationCompat.Builder(ctx, channel)
            .setSmallIcon(R.drawable.ic_stat_agy)
            .setContentTitle(alert.title)
            .setContentText(alert.body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(alert.body))
            .setAutoCancel(true)
            .setContentIntent(contentIntent(ctx, alert.url, tag))
            .setColor(color)
            .setWhen(alert.sentAtMs ?: System.currentTimeMillis())
            .setShowWhen(true)
            .setPriority(if (alert.timeSensitive) NotificationCompat.PRIORITY_HIGH else NotificationCompat.PRIORITY_DEFAULT)
            .setCategory(if (alert.timeSensitive) NotificationCompat.CATEGORY_REMINDER else NotificationCompat.CATEGORY_STATUS)
        brandLargeIcon(ctx)?.let(builder::setLargeIcon)
        try {
            NotificationManagerCompat.from(ctx).notify(tag, ALERT_NOTIFICATION_ID, builder.build())
        } catch (t: Throwable) {
            Log.w(LOG, "notify alert failed: ${t.message}")
        }
    }

    // ---------------------------------------------------------------- 内部工具

    /** 点击通知 → 打开 MainActivity 并带上 url；requestKey 区分不同通知，避免 PendingIntent 相互覆盖。 */
    internal fun contentIntent(context: Context, path: String, requestKey: String): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            action = ACTION_OPEN_FROM_NOTIFICATION
            putExtra(EXTRA_DEEP_LINK, sanitizeDeepLinkPath(path) ?: "/")
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        return PendingIntent.getActivity(
            context,
            requestKey.hashCode(),
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    @Volatile
    private var cachedBrandIcon: Bitmap? = null

    /** iOS 锁屏卡片同款彩色品牌大图标（带缓存，供提醒通知与实时状态通知复用）。 */
    internal fun brandLargeIcon(context: Context): Bitmap? {
        cachedBrandIcon?.let { if (!it.isRecycled) return it }
        return runCatching {
            BitmapFactory.decodeResource(context.applicationContext.resources, R.drawable.ic_notif_brand)
        }.getOrNull()?.also { cachedBrandIcon = it }
    }

    internal fun notificationsAllowed(context: Context): Boolean = try {
        NotificationManagerCompat.from(context).areNotificationsEnabled() &&
            (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED)
    } catch (_: Throwable) {
        false
    }

    /** 设备名，作为服务端设备列表里的 label（如 "Google Pixel 8"）。 */
    fun defaultDeviceLabel(): String {
        val maker = Build.MANUFACTURER.orEmpty().trim()
        val model = Build.MODEL.orEmpty().trim()
        val label = when {
            model.isEmpty() -> maker
            maker.isEmpty() || model.startsWith(maker, ignoreCase = true) -> model
            else -> "${maker.replaceFirstChar { it.uppercase() }} $model"
        }
        return label.ifEmpty { "Android" }
    }

    private fun ensureAlertChannels(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return
        val normal = NotificationChannel(
            CHANNEL_ALERTS,
            context.getString(R.string.push_channel_alerts),
            NotificationManager.IMPORTANCE_DEFAULT,
        ).apply { description = context.getString(R.string.push_channel_alerts_desc) }
        val urgent = NotificationChannel(
            CHANNEL_ALERTS_URGENT,
            context.getString(R.string.push_channel_alerts_urgent),
            NotificationManager.IMPORTANCE_HIGH,
        ).apply {
            description = context.getString(R.string.push_channel_alerts_urgent_desc)
            enableVibration(true)
        }
        nm.createNotificationChannels(listOf(normal, urgent))
    }

    private fun ensureFirebase(): Boolean {
        val ctx = appContext ?: return false
        return try {
            FirebaseApp.getApps(ctx).isNotEmpty() || FirebaseApp.initializeApp(ctx) != null
        } catch (t: Throwable) {
            Log.w(LOG, "Firebase unavailable: ${t.message}")
            false
        }
    }

    private fun prefs(context: Context) = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}
