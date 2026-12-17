package com.antigravity.mobile.push

import android.annotation.SuppressLint
import android.app.Activity
import android.app.Application
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.os.Build
import android.os.Bundle
import android.util.Log
import androidx.annotation.RequiresApi
import androidx.core.app.NotificationCompat
import com.antigravity.mobile.R
import com.antigravity.mobile.model.ServerConfig
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Agent 运行状态的常驻/进行中通知，作用相当于 iOS 实时活动。对照
 * ios-app/Sources/Services/LiveActivityManager.swift 与 ios-app/Shared/AgentActivityAttributes.swift。
 *
 * - 每个对话一条通知（tag = "agy-status:<cascadeId>"），运行中/等待批准时 ongoing，带进度条和计时器；
 * - 等待批准时切到高重要性渠道并提醒一次；
 * - 结束态改写为「已完成/失败」，可划掉，10 分钟后自动消失（取消 30 秒），对照 iOS dismissalPolicy；
 * - Android 16 且系统允许时，最紧急的一条申请 promoted ongoing（Live Update，状态栏胶囊），同一时刻只推一条；
 * - 状态数据来源：FCM type=status（看板 #4）与前后台切换时拉取 /live-activity/active 快照。
 */
object AgentStatusNotifier {
    const val CHANNEL_AGENT_STATUS = "agy_agent_status"
    /** 等待批准时使用的高重要性渠道。 */
    const val CHANNEL_AGENT_STATUS_URGENT = "agy_agent_status_urgent"
    /** 服务端 6 个以上对话同时运行时的汇总卡片 id（对照 iOS overflowSummaryCascadeID）。 */
    const val OVERFLOW_SUMMARY_ID = "__agy_overflow_summary__"
    /** 本地测试卡片的 id 前缀（对照 iOS la-test-）。 */
    const val TEST_ID_PREFIX = "agy-test-"

    internal const val TAG_PREFIX = "agy-status:"
    internal const val NOTIFICATION_ID = 0x5A47
    internal const val LIVE_ACTIVITY_ACTIVE_PATH = "/__agy/api/push/apns/live-activity/active"
    internal const val EXTRA_REQUEST_PROMOTED_ONGOING = "android.requestPromotedOngoing"

    private const val EXTRA_STATUS = "agy.status"
    private const val EXTRA_TITLE = "agy.title"
    private const val EXTRA_STEPS = "agy.steps"
    private const val EXTRA_ACTION = "agy.action"
    private const val EXTRA_PENDING = "agy.pending"
    private const val EXTRA_STARTED = "agy.started"
    private const val EXTRA_UPDATED = "agy.updated"

    private const val SYNC_MIN_INTERVAL_MS = 2_000L
    private const val TRACK_PRUNE_MS = 60 * 60 * 1000L
    private const val LOG = "AgentStatusNotifier"

    /** 对照 AgentActivityAttributes.ContentState.status 的取值。 */
    enum class Status(val wire: String) {
        RUNNING("RUNNING"),
        WAITING_APPROVAL("WAITING_APPROVAL"),
        COMPLETED("COMPLETED"),
        FAILED("FAILED"),
        CANCELLED("CANCELLED");

        val isEnded: Boolean
            get() = this == COMPLETED || this == FAILED || this == CANCELLED

        companion object {
            fun fromWire(raw: String?): Status = entries.firstOrNull { it.wire == raw } ?: RUNNING
        }
    }

    /** 对照 AgentActivityAttributes（cascadeId 即对话 id，对应 /c/<cascadeId>）。时间用 epoch 毫秒。 */
    data class AgentStatus(
        val cascadeId: String,
        val conversationTitle: String,
        val status: Status,
        val stepCount: Int = 0,
        val latestAction: String = "",
        val runningTaskCount: Int = 0,
        val activeTaskTitle: String? = null,
        val activeTaskCommand: String? = null,
        val hasPendingAction: Boolean = false,
        val startedAtMs: Long? = null,
        val lastUpdatedMs: Long = System.currentTimeMillis(),
    )

    private val lock = Any()
    private val tracked = HashMap<String, AgentStatus>()
    /** 每个对话最近一条 FCM status 的服务端 sentAt。乱序判断只拿服务端时间和服务端时间比，不受手机时钟偏差影响。 */
    private val lastFcmSentAt = HashMap<String, Long>()
    private var promotedId: String? = null
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    @Volatile private var syncing = false
    @Volatile private var lastSyncAtMs = 0L
    private var lifecycleCallbacks: Application.ActivityLifecycleCallbacks? = null
    private var observedApp: Application? = null
    private var startedActivities = 0

    /** 创建状态通知渠道（Application.onCreate 调用）。 */
    fun ensureChannels(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return
        // 普通状态渠道：静默 DEFAULT（Live Update 要求渠道不能是 MIN），只在状态栏常驻，不响铃不振动
        val normal = NotificationChannel(
            CHANNEL_AGENT_STATUS,
            context.getString(R.string.push_channel_agent_status),
            NotificationManager.IMPORTANCE_DEFAULT,
        ).apply {
            description = context.getString(R.string.push_channel_agent_status_desc)
            setSound(null, null)
            enableVibration(false)
            setShowBadge(false)
        }
        val urgent = NotificationChannel(
            CHANNEL_AGENT_STATUS_URGENT,
            context.getString(R.string.push_channel_agent_status_urgent),
            NotificationManager.IMPORTANCE_HIGH,
        ).apply {
            description = context.getString(R.string.push_channel_agent_status_urgent_desc)
            enableVibration(true)
            setShowBadge(false)
        }
        nm.createNotificationChannels(listOf(normal, urgent))
    }

    /**
     * 对照 LiveActivityManager.startObserving：iOS 在这里接 ActivityKit 的 token/活动流；
     * Android 没有这些，改为监听前后台切换——回到前台和退到后台时各拉一次活动快照（iOS 也在这两个时机同步），
     * 每次页面恢复时刷新通知权限状态（覆盖用户在权限弹窗或系统设置里改了开关的情况）。
     */
    fun startObserving(context: Context) {
        val app = context.applicationContext as? Application ?: return
        synchronized(lock) {
            if (lifecycleCallbacks != null) return
            val cb = object : Application.ActivityLifecycleCallbacks {
                override fun onActivityStarted(activity: Activity) {
                    val becameForeground = synchronized(lock) { startedActivities++ == 0 }
                    if (becameForeground) syncFromConfig(app, force = true)
                }

                override fun onActivityStopped(activity: Activity) {
                    val wentBackground = synchronized(lock) {
                        startedActivities = (startedActivities - 1).coerceAtLeast(0)
                        startedActivities == 0 && !activity.isChangingConfigurations
                    }
                    if (wentBackground) syncFromConfig(app, force = false)
                }

                override fun onActivityResumed(activity: Activity) = PushManager.refreshPermissionStatus(activity)
                override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) = Unit
                override fun onActivityPaused(activity: Activity) = Unit
                override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) = Unit
                override fun onActivityDestroyed(activity: Activity) = Unit
            }
            app.registerActivityLifecycleCallbacks(cb)
            lifecycleCallbacks = cb
            observedApp = app
        }
    }

    fun stopObserving() {
        synchronized(lock) {
            lifecycleCallbacks?.let { observedApp?.unregisterActivityLifecycleCallbacks(it) }
            lifecycleCallbacks = null
            observedApp = null
            startedActivities = 0
        }
    }

    private fun syncFromConfig(context: Context, force: Boolean) {
        scope.launch {
            val cfg = runCatching { ServerConfig.load(context) }.getOrNull() ?: return@launch
            val origin = cfg.lastActiveOrigin ?: cfg.allOrigins.firstOrNull()?.origin ?: return@launch
            syncActiveFromServer(context, origin, force)
        }
    }

    /**
     * 从服务端拉当前活跃的 agent 状态并刷新通知。对照 syncActiveActivitiesFromServer：
     * 开关关闭或没有通知权限时不做；非 force 时 2 秒内只拉一次；先试 origin，再按配置顺序试其他线路。
     */
    suspend fun syncActiveFromServer(context: Context, origin: String, force: Boolean = false) {
        val ctx = context.applicationContext
        val cfg = runCatching { ServerConfig.load(ctx) }.getOrNull() ?: return
        if (!cfg.liveActivityEnabled || !PushManager.notificationsAllowed(ctx)) return
        val now = System.currentTimeMillis()
        synchronized(lock) {
            if (syncing) return
            if (!force && now - lastSyncAtMs < SYNC_MIN_INTERVAL_MS) return
            syncing = true
            lastSyncAtMs = now
        }
        try {
            val origins = LinkedHashSet<String>()
            ServerConfig.normalizeOrigin(origin)?.let(origins::add) ?: origins.add(origin)
            cfg.allOrigins.forEach { origins.add(it.origin) }
            for (o in origins) {
                val timeout = if (runCatching { ServerConfig.isLANOrigin(o) }.getOrDefault(false)) 1_300 else 3_500
                val resp = PushHttp.get(o, LIVE_ACTIVITY_ACTIVE_PATH, timeout)
                if (!resp.isSuccess) continue
                val items = ActiveSnapshotParser.parse(resp.body) ?: continue
                reconcileWithServerSnapshots(ctx, items)
                return
            }
        } finally {
            syncing = false
        }
    }

    /**
     * 对照 reconcileWithServerSnapshots：
     * - 本地还在显示、服务端已不在活跃列表的卡片：汇总卡片或服务端进入汇总模式 → 直接撤掉；
     *   运行中/等待批准 → 改写为「任务已完成，轻点查看结果」并保留 10 分钟；
     * - 服务端列表里的卡片：新建或更新（本地已结束且比快照新的不复活）。
     * 例外：快照为空时不撤任何卡片。服务端没开 APNs（只用 FCM）时这个接口恒返回空列表，
     * 无法区分“都结束了”和“服务端不跟踪”，此时以 FCM 的 status 消息为准，卡片靠 30 分钟超时兜底。
     */
    private fun reconcileWithServerSnapshots(context: Context, items: List<AgentStatus>) {
        val now = System.currentTimeMillis()
        val serverIds = items.map { it.cascadeId }.toSet()
        val overflowMode = OVERFLOW_SUMMARY_ID in serverIds
        if (items.isNotEmpty()) {
            for ((id, local) in visibleStatuses(context)) {
                if (id.startsWith(TEST_ID_PREFIX) || id in serverIds) continue
                if (id == OVERFLOW_SUMMARY_ID || overflowMode) {
                    dismiss(context, id)
                } else if (!local.status.isEnded) {
                    showOrUpdate(
                        context,
                        local.copy(
                            status = Status.COMPLETED,
                            latestAction = AgentStatusContent.DEFAULT_COMPLETED_ACTION,
                            hasPendingAction = false,
                            runningTaskCount = 0,
                            activeTaskTitle = null,
                            activeTaskCommand = null,
                            lastUpdatedMs = now,
                        ),
                    )
                }
            }
        }
        for (item in items) {
            val local = synchronized(lock) { tracked[item.cascadeId] } ?: restoreFromSystem(context, item.cascadeId)
            if (local != null && local.status.isEnded && local.lastUpdatedMs > item.lastUpdatedMs) continue
            showOrUpdate(context, item.copy(startedAtMs = item.startedAtMs ?: local?.startedAtMs?.takeIf { !local.status.isEnded }))
        }
    }

    /** FCM data 消息入口；是状态消息并已处理返回 true（提醒类消息返回 false，由 PushManager 弹出）。 */
    fun onPushPayload(context: Context, data: Map<String, String>): Boolean {
        val payload = PushPayload.parse(data) as? PushPayload.StatusUpdate ?: return false
        val ctx = context.applicationContext
        val cfg = runCatching { ServerConfig.load(ctx) }.getOrNull()
        if (cfg != null && !cfg.liveActivityEnabled) return true // 用户关了状态通知：吞掉，不显示
        val incoming = payload.status
        val prev = synchronized(lock) { tracked[incoming.cascadeId] } ?: restoreFromSystem(ctx, incoming.cascadeId)
        // FCM 不保证顺序：sentAt 比这个对话上一条 FCM 更早的直接丢弃
        val stale = synchronized(lock) {
            val isStale = isStaleFcm(payload.sentAtMs, lastFcmSentAt[incoming.cascadeId])
            if (!isStale) payload.sentAtMs?.let { lastFcmSentAt[incoming.cascadeId] = it }
            isStale
        }
        if (stale) return true
        val merged = if (prev != null && !prev.status.isEnded && !incoming.status.isEnded) {
            // FCM 精简负载不带开始时间和后台任务详情：沿用快照里拿到的开始时间，计时器不跳
            incoming.copy(startedAtMs = incoming.startedAtMs ?: prev.startedAtMs)
        } else {
            incoming
        }
        showOrUpdate(ctx, merged)
        return true
    }

    @SuppressLint("MissingPermission")
    fun showOrUpdate(context: Context, status: AgentStatus) {
        val ctx = context.applicationContext
        if (!PushManager.notificationsAllowed(ctx)) return
        val nm = ctx.getSystemService(NotificationManager::class.java) ?: return
        val id = status.cascadeId
        if (id.isBlank()) return

        val prev: AgentStatus?
        val withStart: AgentStatus
        val oldPromoted: String?
        val newPromoted: String?
        synchronized(lock) {
            prev = tracked[id]
            withStart = if (status.status.isEnded) {
                status
            } else {
                // 计时起点：服务端给的 startedAt，否则沿用本轮运行第一次看到的时间
                val keep = prev?.takeIf { !it.status.isEnded }?.startedAtMs
                status.copy(startedAtMs = status.startedAtMs ?: keep ?: status.lastUpdatedMs)
            }
            tracked[id] = withStart
            pruneLocked(System.currentTimeMillis())
            oldPromoted = promotedId
            newPromoted = electPromotedLocked()
            promotedId = newPromoted
        }

        val content = AgentStatusContent.from(withStart)
        val wasUrgent = prev?.let { AgentStatusContent.isAwaitingApproval(it) } ?: false
        try {
            if (content.urgent && !wasUrgent) {
                // 刚进入等待批准：先撤再发，确保换到高重要性渠道并提醒一次（onlyAlertOnce 不会吞掉）
                nm.cancel(tagFor(id), NOTIFICATION_ID)
            }
            nm.notify(tagFor(id), NOTIFICATION_ID, build(ctx, withStart, content, promote = newPromoted == id))
            if (oldPromoted != null && oldPromoted != id && oldPromoted != newPromoted) {
                // 胶囊换给了别的对话：把原来那条按普通常驻通知重发一次
                synchronized(lock) { tracked[oldPromoted] }?.takeIf { !it.status.isEnded }?.let { old ->
                    nm.notify(tagFor(old.cascadeId), NOTIFICATION_ID, build(ctx, old, AgentStatusContent.from(old), promote = false))
                }
            }
            if (newPromoted != null && newPromoted != id && newPromoted != oldPromoted) {
                // 胶囊换到了另一条（比如当前这条刚结束）：把它按 Live Update 重发
                synchronized(lock) { tracked[newPromoted] }?.let { next ->
                    nm.notify(tagFor(next.cascadeId), NOTIFICATION_ID, build(ctx, next, AgentStatusContent.from(next), promote = true))
                }
            }
        } catch (t: Throwable) {
            Log.w(LOG, "notify status failed: ${t.message}")
        }
    }

    /** 用户打开某个已结束的对话后，收起它的状态通知。对照 dismissEndedActivity(for:)。 */
    fun dismissIfEnded(context: Context, cascadeId: String) {
        val st = synchronized(lock) { tracked[cascadeId] } ?: restoreFromSystem(context, cascadeId) ?: return
        if (st.status.isEnded) dismiss(context, cascadeId)
    }

    fun dismiss(context: Context, cascadeId: String) {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return
        val wasPromoted: Boolean
        val next: AgentStatus?
        synchronized(lock) {
            tracked.remove(cascadeId)
            wasPromoted = promotedId == cascadeId
            if (wasPromoted) promotedId = electPromotedLocked()
            next = if (wasPromoted) promotedId?.let { tracked[it] } else null
        }
        runCatching { nm.cancel(tagFor(cascadeId), NOTIFICATION_ID) }
        // 原来的胶囊撤了，把胶囊让给下一条
        next?.let { showOrUpdate(context, it) }
    }

    fun dismissAll(context: Context) {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return
        synchronized(lock) {
            tracked.clear()
            lastFcmSentAt.clear()
            promotedId = null
        }
        runCatching {
            nm.activeNotifications
                .filter { it.id == NOTIFICATION_ID && it.tag?.startsWith(TAG_PREFIX) == true }
                .forEach { nm.cancel(it.tag, it.id) }
        }
    }

    /**
     * 对照 sendTestLiveActivityNative。iOS 的测试走 APNs 实时活动接口（/apns/live-activity/test，只发 iOS 设备），
     * 服务端没有给安卓发状态测试的接口，所以这里在本机演示一遍完整流程：运行中 → 等待批准 → 已完成。
     * 推送链路本身用「测试推送」（PushManager.sendTestPush）验证。
     */
    suspend fun sendTest(context: Context, origin: String): NativeResult {
        val ctx = context.applicationContext
        val cfg = runCatching { ServerConfig.load(ctx) }.getOrNull()
        if (cfg != null && !cfg.liveActivityEnabled) return NativeResult(false, "请先打开「状态通知」开关")
        PushManager.refreshPermissionStatus(ctx)
        if (!PushManager.notificationsAllowed(ctx)) return NativeResult(false, PushManager.MSG_NOTIFICATIONS_DISABLED)

        // 撤掉上一次的测试卡片（对照 dismissTestActivities）
        visibleStatuses(ctx).keys.filter { it.startsWith(TEST_ID_PREFIX) }.forEach { dismiss(ctx, it) }
        val now = System.currentTimeMillis()
        val base = AgentStatus(
            cascadeId = TEST_ID_PREFIX + now,
            conversationTitle = "测试对话",
            status = Status.RUNNING,
            stepCount = 3,
            latestAction = "正在整理项目结构",
            runningTaskCount = 1,
            activeTaskTitle = "检查依赖",
            activeTaskCommand = "npm test",
            startedAtMs = now,
            lastUpdatedMs = now,
        )
        showOrUpdate(ctx, base)
        scope.launch {
            delay(4_000)
            showOrUpdate(
                ctx,
                base.copy(
                    status = Status.WAITING_APPROVAL,
                    stepCount = 4,
                    latestAction = "rm -rf build",
                    hasPendingAction = true,
                    lastUpdatedMs = System.currentTimeMillis(),
                ),
            )
            delay(6_000)
            showOrUpdate(
                ctx,
                base.copy(
                    status = Status.COMPLETED,
                    stepCount = 5,
                    latestAction = AgentStatusContent.DEFAULT_COMPLETED_ACTION,
                    runningTaskCount = 0,
                    activeTaskTitle = null,
                    activeTaskCommand = null,
                    lastUpdatedMs = System.currentTimeMillis(),
                ),
            )
        }
        return NativeResult(true, "已显示测试状态通知，下拉通知栏或看锁屏即可查看")
    }

    // ---------------------------------------------------------------- 构建通知

    private fun build(context: Context, st: AgentStatus, c: AgentStatusContent, promote: Boolean): Notification {
        val tag = tagFor(st.cascadeId)
        val pi = PushManager.contentIntent(context, c.deepLinkPath, tag)
        val extras = Bundle().apply {
            putString(EXTRA_STATUS, st.status.wire)
            putString(EXTRA_TITLE, st.conversationTitle)
            putInt(EXTRA_STEPS, st.stepCount)
            putString(EXTRA_ACTION, st.latestAction)
            putBoolean(EXTRA_PENDING, st.hasPendingAction)
            st.startedAtMs?.let { putLong(EXTRA_STARTED, it) }
            putLong(EXTRA_UPDATED, st.lastUpdatedMs)
        }
        // 锁屏只显示状态，不露出对话标题和命令
        val publicVersion = NotificationCompat.Builder(context, c.channelId)
            .setSmallIcon(R.drawable.ic_stat_agy)
            .setContentTitle(context.getString(R.string.app_name))
            .setContentText(c.subText)
            .setColor(c.accentColor)
            .build()

        if (promote && c.promotable && Build.VERSION.SDK_INT >= 36 && canPostPromoted(context)) {
            return buildPromoted(context, c, pi, extras, publicVersion)
        }

        val b = NotificationCompat.Builder(context, c.channelId)
            .setSmallIcon(R.drawable.ic_stat_agy)
            .setContentTitle(c.title)
            .setContentText(c.promotedPrimaryLine)
            .setSubText(c.statusBadge)
            .setStyle(NotificationCompat.BigTextStyle().bigText(c.bigText))
            .setContentIntent(pi)
            .setOngoing(c.ongoing)
            .setAutoCancel(c.autoCancel)
            .setOnlyAlertOnce(true)
            .setColor(c.accentColor)
            .setCategory(c.category)
            .setPriority(if (c.urgent) NotificationCompat.PRIORITY_HIGH else NotificationCompat.PRIORITY_LOW)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setPublicVersion(publicVersion)
            .setTimeoutAfter(c.timeoutAfterMs)
            .addExtras(extras)
        PushManager.brandLargeIcon(context)?.let(b::setLargeIcon)
        if (c.urgent) {
            b.addAction(0, "去确认", pi)
        }
        when (c.progress) {
            AgentStatusContent.Progress.INDETERMINATE -> b.setProgress(0, 0, true)
            AgentStatusContent.Progress.AWAITING_APPROVAL -> b.setProgress(100, 75, false)
            AgentStatusContent.Progress.NONE -> Unit
        }
        val base = c.chronometerBaseMs
        if (base != null) {
            b.setWhen(base).setShowWhen(true).setUsesChronometer(true)
        } else {
            b.setWhen(st.lastUpdatedMs).setShowWhen(true)
        }
        return b.build()
    }

    /** Android 16 Live Update：标准 ProgressStyle 模板 + requestPromotedOngoing + 状态栏短文本（对照参考实现 LiveUpdateSupport）。 */
    @RequiresApi(36)
    private fun buildPromoted(
        context: Context,
        c: AgentStatusContent,
        pi: PendingIntent,
        extras: Bundle,
        publicVersion: Notification,
    ): Notification {
        val style = if (c.progress == AgentStatusContent.Progress.AWAITING_APPROVAL) {
            Notification.ProgressStyle()
                .setStyledByProgress(true)
                .setProgressIndeterminate(false)
                .addProgressSegment(Notification.ProgressStyle.Segment(75).setColor(AgentStatusContent.COLOR_INDIGO))
                .addProgressSegment(Notification.ProgressStyle.Segment(25).setColor(AgentStatusContent.COLOR_AMBER))
                .setProgress(75)
        } else {
            Notification.ProgressStyle()
                .setProgressIndeterminate(true)
                .addProgressSegment(Notification.ProgressStyle.Segment(100).setColor(AgentStatusContent.COLOR_INDIGO))
        }
        extras.putBoolean(EXTRA_REQUEST_PROMOTED_ONGOING, true)
        // Android 16 ProgressStyle 槽位顺序（实机验证）：
        //   第 1 行 (contentTitle + • 计时)：对话标题
        //   第 2 行 (subText，主视觉行)：正在执行的命令 / 最新动作
        //   第 3 行 (contentText，紧贴进度条上方)：状态 · 第 N 步（与 iOS 从上到下顺序一致）
        val b = Notification.Builder(context, c.channelId)
            .setSmallIcon(R.drawable.ic_stat_agy)
            .setContentTitle(c.title)
            .setSubText(c.promotedPrimaryLine)
            .setContentText(c.subText)
            .setColor(c.accentColor)
            .setContentIntent(pi)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .setPublicVersion(publicVersion)
            .setCategory(Notification.CATEGORY_PROGRESS)
            .setShortCriticalText(c.shortCriticalText)
            .setStyle(style)
            .setTimeoutAfter(c.timeoutAfterMs)
            .addExtras(extras)
        PushManager.brandLargeIcon(context)?.let(b::setLargeIcon)
        if (c.urgent) {
            b.addAction(Notification.Action.Builder(null, "去确认", pi).build())
        }
        c.chronometerBaseMs?.let { b.setWhen(it).setShowWhen(true).setUsesChronometer(true) }
        return b.build()
    }

    private fun canPostPromoted(context: Context): Boolean {
        if (Build.VERSION.SDK_INT < 36) return false
        return try {
            context.getSystemService(NotificationManager::class.java)?.canPostPromotedNotifications() == true
        } catch (_: Throwable) {
            false
        }
    }

    // ---------------------------------------------------------------- 内部状态

    /**
     * 选出唯一一条申请 Live Update 的对话（一个 App 同时推多条会挤占 OEM 灵动岛槽位）：
     * 等待批准优先；同等紧急时保持当前那条不跳；否则选最近更新的。
     */
    private fun electPromotedLocked(): String? {
        val candidates = tracked.values.filter { !it.status.isEnded }
        if (candidates.isEmpty()) return null
        val topUrgent = candidates.any { AgentStatusContent.isAwaitingApproval(it) }
        val tier = candidates.filter { AgentStatusContent.isAwaitingApproval(it) == topUrgent }
        promotedId?.let { cur -> if (tier.any { it.cascadeId == cur }) return cur }
        return tier.maxByOrNull { it.lastUpdatedMs }?.cascadeId
    }

    private fun pruneLocked(now: Long) {
        tracked.entries.removeAll { (_, v) -> v.status.isEnded && now - v.lastUpdatedMs > TRACK_PRUNE_MS }
        lastFcmSentAt.entries.removeAll { (_, t) -> now - t > TRACK_PRUNE_MS }
    }

    /** 两条都带服务端 sentAt 且新来的更早时才算乱序；缺 sentAt 时不丢（兼容旧服务端）。 */
    internal fun isStaleFcm(sentAtMs: Long?, lastSentAtMs: Long?): Boolean =
        sentAtMs != null && lastSentAtMs != null && sentAtMs < lastSentAtMs

    private fun tagFor(cascadeId: String) = TAG_PREFIX + cascadeId

    /** 系统里还在显示的状态通知（进程重启后内存是空的，从通知 extras 恢复）。 */
    private fun visibleStatuses(context: Context): Map<String, AgentStatus> {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return emptyMap()
        val out = LinkedHashMap<String, AgentStatus>()
        val active = runCatching { nm.activeNotifications.toList() }.getOrDefault(emptyList())
        for (sbn in active) {
            val tag = sbn.tag ?: continue
            if (sbn.id != NOTIFICATION_ID || !tag.startsWith(TAG_PREFIX)) continue
            val id = tag.removePrefix(TAG_PREFIX)
            val st = synchronized(lock) { tracked[id] } ?: fromExtras(id, sbn.notification.extras) ?: continue
            out[id] = st
        }
        return out
    }

    private fun restoreFromSystem(context: Context, cascadeId: String): AgentStatus? {
        val nm = context.getSystemService(NotificationManager::class.java) ?: return null
        val sbn = runCatching {
            nm.activeNotifications.firstOrNull { it.id == NOTIFICATION_ID && it.tag == tagFor(cascadeId) }
        }.getOrNull() ?: return null
        val st = fromExtras(cascadeId, sbn.notification.extras) ?: return null
        synchronized(lock) { tracked.putIfAbsent(cascadeId, st) }
        return st
    }

    private fun fromExtras(cascadeId: String, extras: Bundle?): AgentStatus? {
        val wire = extras?.getString(EXTRA_STATUS) ?: return null
        return AgentStatus(
            cascadeId = cascadeId,
            conversationTitle = extras.getString(EXTRA_TITLE).orEmpty(),
            status = Status.fromWire(wire),
            stepCount = extras.getInt(EXTRA_STEPS, 0),
            latestAction = extras.getString(EXTRA_ACTION).orEmpty(),
            hasPendingAction = extras.getBoolean(EXTRA_PENDING, false),
            startedAtMs = if (extras.containsKey(EXTRA_STARTED)) extras.getLong(EXTRA_STARTED) else null,
            lastUpdatedMs = extras.getLong(EXTRA_UPDATED, 0L),
        )
    }
}
