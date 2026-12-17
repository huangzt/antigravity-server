package com.antigravity.mobile.push

import android.content.Context

/**
 * Agent 运行状态的常驻/进行中通知，作用相当于 iOS 实时活动。对照
 * ios-app/Sources/Services/LiveActivityManager.swift 与 ios-app/Shared/AgentActivityAttributes.swift。
 * Android 用 ongoing 通知（Android 16 可用 Notification.ProgressStyle / promoted ongoing）实现。
 *
 * 所有方法都是桩：TODO(push) 实现。
 */
object AgentStatusNotifier {
    const val CHANNEL_AGENT_STATUS = "agy_agent_status"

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

    /** 创建状态通知渠道（Application.onCreate 调用）。 */
    fun ensureChannels(context: Context) {
        // TODO(push)
    }

    /** 对照 LiveActivityManager.startObserving。 */
    fun startObserving(context: Context) {
        // TODO(push)
    }

    fun stopObserving() {
        // TODO(push)
    }

    /** 从服务端拉当前活跃的 agent 状态并刷新通知。对照 syncActiveActivitiesFromServer。 */
    suspend fun syncActiveFromServer(context: Context, origin: String, force: Boolean = false) {
        // TODO(push)
    }

    /** FCM data 消息入口；是状态消息并已处理返回 true。 */
    fun onPushPayload(context: Context, data: Map<String, String>): Boolean {
        // TODO(push)
        return false
    }

    fun showOrUpdate(context: Context, status: AgentStatus) {
        // TODO(push)
    }

    /** 用户打开某个已结束的对话后，收起它的状态通知。对照 dismissEndedActivity(for:)。 */
    fun dismissIfEnded(context: Context, cascadeId: String) {
        // TODO(push)
    }

    fun dismiss(context: Context, cascadeId: String) {
        // TODO(push)
    }

    fun dismissAll(context: Context) {
        // TODO(push)
    }

    /** 对照 sendTestLiveActivityNative。 */
    suspend fun sendTest(context: Context, origin: String): NativeResult {
        // TODO(push)
        return NativeResult(ok = false, message = "not implemented")
    }
}
