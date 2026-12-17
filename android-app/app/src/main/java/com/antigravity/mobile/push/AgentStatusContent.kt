package com.antigravity.mobile.push

import com.antigravity.mobile.push.AgentStatusNotifier.AgentStatus
import com.antigravity.mobile.push.AgentStatusNotifier.Status

/**
 * Agent 状态 → 通知栏卡片内容映射。纯函数、不依赖 Android，便于单测。
 * 文案、图标语义与信息排列顺序严格对照 ios-app/ActivityExtension/AgentActivityView.swift：
 *   ① 对话标题 + 状态徽标
 *   ② 运行中后台任务/命令（如有）
 *   ③ 当前最新动作（latestAction）
 *   ④ 底部元信息：状态 · 第 N 步 · N 个任务（待审批时附带确认引导）
 */
data class AgentStatusContent(
    val title: String,
    /** 当前最新动作正文。 */
    val text: String,
    /** 对照 iOS 右上角状态胶囊（执行中 / 待审批 / N 任务运行中 / 已完成 / 执行出错 / 已停止）。 */
    val statusBadge: String,
    /** 运行中的后台命令或任务行（对照 iOS runningTaskChip），排在动作之前；无则为 null。 */
    val taskLine: String?,
    /** Android 16 ProgressStyle 第 2 行主内容（有后台命令时优先展示命令与动作）。 */
    val promotedPrimaryLine: String,
    /** 底部元信息行：状态 · 第 N 步 · N 个任务（贴近进度条上方或卡片底部）。 */
    val subText: String,
    /** 展开后的多行正文：按 iOS 顺序（任务命令 → 最新动作 → 底部步数/任务元信息）。 */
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
        const val DEFAULT_TITLE = "Antigravity"
        const val DEFAULT_RUNNING_ACTION = "正在分析并处理任务…"
        const val DEFAULT_WAITING_ACTION = "有操作等待你确认"
        const val DEFAULT_COMPLETED_ACTION = "任务已完成，轻点查看结果"
        const val DEFAULT_FAILED_ACTION = "任务出错，轻点查看详情"
        const val DEFAULT_CANCELLED_ACTION = "任务已停止"
        const val APPROVAL_HINT = "轻点查看并确认"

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

        /** 对照 iOS AgentActivityView statusBadge / expandedTrailingBadge 文案。 */
        fun statusLabel(status: Status, runningTaskCount: Int = 0): String = when (status) {
            Status.RUNNING -> if (runningTaskCount > 0) "${runningTaskCount} 任务运行中" else "执行中"
            Status.WAITING_APPROVAL -> "待审批"
            Status.COMPLETED -> "已完成"
            Status.FAILED -> "执行出错"
            Status.CANCELLED -> "已停止"
        }

        /** 是否处于“待审批”：状态为 WAITING_APPROVAL，或运行中但有待批准操作。 */
        fun isAwaitingApproval(s: AgentStatus): Boolean =
            !s.status.isEnded && (s.status == Status.WAITING_APPROVAL || s.hasPendingAction)

        fun from(s: AgentStatus): AgentStatusContent {
            val ended = s.status.isEnded
            val waiting = isAwaitingApproval(s)
            val effective = if (waiting) Status.WAITING_APPROVAL else s.status
            val action = s.latestAction.trim()

            val text = when (effective) {
                Status.RUNNING -> action.ifEmpty { DEFAULT_RUNNING_ACTION }
                Status.WAITING_APPROVAL -> action.ifEmpty { DEFAULT_WAITING_ACTION }
                Status.COMPLETED -> action.ifEmpty { DEFAULT_COMPLETED_ACTION }
                Status.FAILED -> action.ifEmpty { DEFAULT_FAILED_ACTION }
                Status.CANCELLED -> DEFAULT_CANCELLED_ACTION
            }

            // 对照 iOS runningTaskChip：仅在运行中且无待审批时展示，排在动作上方
            val taskLine = if (!ended && !waiting) {
                val cmd = s.activeTaskCommand?.trim()?.takeIf { it.isNotEmpty() }
                val taskTitle = s.activeTaskTitle?.trim()?.takeIf { it.isNotEmpty() }
                val primary = cmd ?: taskTitle
                if (primary != null && primary != action) {
                    val extra = if (s.runningTaskCount > 1) " (+${s.runningTaskCount - 1})" else ""
                    "▸ $primary$extra"
                } else {
                    null
                }
            } else {
                null
            }

            val badge = statusLabel(effective, if (ended) 0 else s.runningTaskCount)

            // 底部元信息行：对齐 iOS 底部 HStack（状态 · 第 N 步 · N 个任务）
            val meta = buildList {
                add(badge)
                if (s.stepCount > 0) add("第 ${s.stepCount} 步")
                if (!ended && !waiting && s.runningTaskCount > 0 && effective != Status.RUNNING) {
                    add("${s.runningTaskCount} 个任务")
                }
                if (waiting) add(APPROVAL_HINT)
            }.joinToString(" · ")

            // Android 16 ProgressStyle 第 2 行主内容（标题下方）：优先展示后台命令/当前动作
            val primaryLine = if (taskLine != null) "$taskLine · $text" else text

            // 标准展开通知：按 iOS 锁屏卡片顺序（运行中任务 → 最新动作 → 底部元信息）
            val big = buildList {
                if (taskLine != null) add(taskLine)
                add(text)
                if (s.stepCount > 0 || (!ended && s.runningTaskCount > 0)) {
                    val footer = buildList {
                        if (s.stepCount > 0) add("第 ${s.stepCount} 步")
                        if (!ended && s.runningTaskCount > 0) add("${s.runningTaskCount} 个任务")
                        if (waiting) add(APPROVAL_HINT)
                    }.joinToString(" · ")
                    if (footer.isNotEmpty()) add(footer)
                }
            }.joinToString("\n")

            // 对照 iOS compactTrailingView
            val chip = when {
                waiting -> "待确认"
                effective == Status.COMPLETED -> "已完成"
                effective == Status.FAILED -> "出错"
                effective == Status.CANCELLED -> "已停止"
                s.runningTaskCount > 0 -> "${s.runningTaskCount} 任务"
                s.stepCount > 0 -> "第 ${s.stepCount} 步"
                else -> "执行中"
            }.take(MAX_SHORT_CRITICAL_TEXT_LEN)

            val isSynthetic = s.cascadeId == AgentStatusNotifier.OVERFLOW_SUMMARY_ID ||
                s.cascadeId.startsWith(AgentStatusNotifier.TEST_ID_PREFIX)

            return AgentStatusContent(
                title = s.conversationTitle.trim().ifEmpty { DEFAULT_TITLE },
                text = text,
                statusBadge = badge,
                taskLine = taskLine,
                promotedPrimaryLine = primaryLine,
                subText = meta,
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
