package com.antigravity.mobile.push

import com.antigravity.mobile.push.AgentStatusNotifier.AgentStatus
import com.antigravity.mobile.push.AgentStatusNotifier.Status

/**
 * Agent 状态 → 常驻通知要显示的内容。纯函数、不依赖 Android，便于单测。
 * 对照 ios-app/ActivityExtension/AgentActivityView.swift 的锁屏卡片与灵动岛文案。
 */
data class AgentStatusContent(
    val title: String,
    val text: String,
    /** 状态 · 第 N 步 · N 个任务运行中 */
    val subText: String,
    val bigText: String,
    /** Android 16 状态栏胶囊（setShortCriticalText），不含对话标题或命令，避免泄露隐私。 */
    val shortCriticalText: String,
    val channelId: String,
    /** 运行中/等待批准时为常驻（不可划掉）；结束态可划掉。 */
    val ongoing: Boolean,
    val autoCancel: Boolean,
    val progress: Progress,
    /** 计时器起点（epoch 毫秒），结束态为 null。 */
    val chronometerBaseMs: Long?,
    /** 对照 iOS staleDate（30 分钟）/ 结束后保留 10 分钟 / 取消保留 30 秒。 */
    val timeoutAfterMs: Long,
    val deepLinkPath: String,
    /** 是否可以申请 Android 16 promoted ongoing（Live Update）。 */
    val promotable: Boolean,
    /** 等待批准：用高重要性渠道，进入该状态时提醒一次。 */
    val urgent: Boolean,
    val category: String,
    val accentColor: Int,
) {
    enum class Progress { INDETERMINATE, AWAITING_APPROVAL, NONE }

    companion object {
        const val DEFAULT_TITLE = "Antigravity Agent"
        const val DEFAULT_RUNNING_ACTION = "Agent 正在分析并处理任务…"
        const val DEFAULT_WAITING_ACTION = "有操作等待你批准"
        const val DEFAULT_COMPLETED_ACTION = "任务已完成，轻点查看结果"
        const val DEFAULT_FAILED_ACTION = "任务出错，轻点查看详情"
        const val DEFAULT_CANCELLED_ACTION = "任务已取消"
        const val WAITING_PREFIX = "等待你批准："

        const val STALE_TIMEOUT_MS = 30 * 60 * 1000L
        const val ENDED_RETENTION_MS = 10 * 60 * 1000L
        const val CANCELLED_RETENTION_MS = 30 * 1000L
        const val MAX_SHORT_CRITICAL_TEXT_LEN = 14

        // 与 NotificationCompat.CATEGORY_* 取值一致（直接写字面量，保持纯 JVM）
        const val CATEGORY_PROGRESS = "progress"
        const val CATEGORY_STATUS = "status"

        const val COLOR_INDIGO = 0xFF4F46E5.toInt()
        const val COLOR_AMBER = 0xFFF59E0B.toInt()
        const val COLOR_RED = 0xFFEF4444.toInt()
        const val COLOR_GREEN = 0xFF16A34A.toInt()
        const val COLOR_GRAY = 0xFF6B7280.toInt()

        fun statusLabel(status: Status): String = when (status) {
            Status.RUNNING -> "运行中"
            Status.WAITING_APPROVAL -> "等待批准"
            Status.COMPLETED -> "已完成"
            Status.FAILED -> "失败"
            Status.CANCELLED -> "已取消"
        }

        /** 是否处于“等待批准”：状态为 WAITING_APPROVAL，或运行中但有待批准操作。 */
        fun isAwaitingApproval(s: AgentStatus): Boolean =
            !s.status.isEnded && (s.status == Status.WAITING_APPROVAL || s.hasPendingAction)

        fun from(s: AgentStatus): AgentStatusContent {
            val ended = s.status.isEnded
            val waiting = isAwaitingApproval(s)
            val effective = if (waiting) Status.WAITING_APPROVAL else s.status
            val action = s.latestAction.trim()

            val text = when (effective) {
                Status.RUNNING -> action.ifEmpty { DEFAULT_RUNNING_ACTION }
                Status.WAITING_APPROVAL -> if (action.isEmpty()) DEFAULT_WAITING_ACTION else WAITING_PREFIX + action
                Status.COMPLETED -> action.ifEmpty { DEFAULT_COMPLETED_ACTION }
                Status.FAILED -> action.ifEmpty { DEFAULT_FAILED_ACTION }
                Status.CANCELLED -> DEFAULT_CANCELLED_ACTION
            }

            val sub = buildList {
                add(statusLabel(effective))
                if (s.stepCount > 0) add("第 ${s.stepCount} 步")
                if (!ended && s.runningTaskCount > 0) add("${s.runningTaskCount} 个任务运行中")
            }.joinToString(" · ")

            val big = buildList {
                add(text)
                if (!ended && !waiting) {
                    s.activeTaskTitle?.trim()?.takeIf { it.isNotEmpty() && it != action }?.let { add("当前任务：$it") }
                    s.activeTaskCommand?.trim()?.takeIf { it.isNotEmpty() && it != action }?.let { add("正在执行：$it") }
                }
            }.joinToString("\n")

            val chip = when {
                ended -> statusLabel(effective)
                waiting -> "待批准"
                s.stepCount > 0 -> "第 ${s.stepCount} 步"
                else -> "运行中"
            }.take(MAX_SHORT_CRITICAL_TEXT_LEN)

            val isSynthetic = s.cascadeId == AgentStatusNotifier.OVERFLOW_SUMMARY_ID ||
                s.cascadeId.startsWith(AgentStatusNotifier.TEST_ID_PREFIX)

            return AgentStatusContent(
                title = s.conversationTitle.trim().ifEmpty { DEFAULT_TITLE },
                text = text,
                subText = sub,
                bigText = big,
                shortCriticalText = chip,
                channelId = if (waiting) AgentStatusNotifier.CHANNEL_AGENT_STATUS_URGENT else AgentStatusNotifier.CHANNEL_AGENT_STATUS,
                ongoing = !ended,
                autoCancel = ended,
                progress = when {
                    ended -> Progress.NONE
                    waiting -> Progress.AWAITING_APPROVAL
                    else -> Progress.INDETERMINATE
                },
                chronometerBaseMs = if (ended) null else (s.startedAtMs ?: s.lastUpdatedMs),
                timeoutAfterMs = when (s.status) {
                    Status.CANCELLED -> CANCELLED_RETENTION_MS
                    Status.COMPLETED, Status.FAILED -> ENDED_RETENTION_MS
                    else -> STALE_TIMEOUT_MS
                },
                deepLinkPath = if (isSynthetic) "/" else PushPayload.defaultPath(s.cascadeId),
                promotable = !ended,
                urgent = waiting,
                category = if (ended) CATEGORY_STATUS else CATEGORY_PROGRESS,
                accentColor = when (effective) {
                    Status.RUNNING -> COLOR_INDIGO
                    Status.WAITING_APPROVAL -> COLOR_AMBER
                    Status.COMPLETED -> COLOR_GREEN
                    Status.FAILED -> COLOR_RED
                    Status.CANCELLED -> COLOR_GRAY
                },
            )
        }
    }
}
