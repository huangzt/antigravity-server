package com.antigravity.mobile.push

import com.antigravity.mobile.push.AgentStatusContent.Progress
import com.antigravity.mobile.push.AgentStatusNotifier.AgentStatus
import com.antigravity.mobile.push.AgentStatusNotifier.Status
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** 状态 → 常驻通知内容的映射（对照 iOS AgentActivityView 图标、文案与排列顺序）。 */
class PushStatusContentTest {
    private val t0 = 1_765_000_000_000L

    private fun st(
        status: Status,
        title: String = "重构登录",
        steps: Int = 3,
        action: String = "正在修改 LoginView",
        pending: Boolean = false,
        tasks: Int = 0,
        taskTitle: String? = null,
        taskCmd: String? = null,
        started: Long? = t0,
        id: String = "abc",
    ) = AgentStatus(id, title, status, steps, action, tasks, taskTitle, taskCmd, pending, started, t0 + 60_000)

    @Test
    fun running() {
        val c = AgentStatusContent.from(st(Status.RUNNING, tasks = 1, taskTitle = "检查依赖", taskCmd = "npm test"))
        assertEquals("重构登录", c.title)
        assertEquals("正在修改 LoginView", c.text)
        assertEquals("1 任务运行中", c.statusBadge)
        assertEquals("▸ npm test", c.taskLine)
        assertEquals("▸ npm test · 正在修改 LoginView", c.promotedPrimaryLine)
        assertEquals("1 任务运行中 · 第 3 步", c.subText)
        // 按 iOS 顺序：任务命令 → 最新动作 → 底部步数与任务统计
        assertEquals("▸ npm test\n正在修改 LoginView\n第 3 步 · 1 个任务", c.bigText)
        assertEquals("1 任务", c.shortCriticalText)
        assertEquals(AgentStatusNotifier.CHANNEL_AGENT_STATUS, c.channelId)
        assertTrue(c.ongoing)
        assertFalse(c.autoCancel)
        assertEquals(Progress.INDETERMINATE, c.progress)
        assertEquals(t0, c.chronometerBaseMs)
        assertEquals(AgentStatusContent.STALE_TIMEOUT_MS, c.timeoutAfterMs)
        assertEquals("/c/abc", c.deepLinkPath)
        assertTrue(c.promotable)
        assertFalse(c.urgent)
        assertEquals(AgentStatusContent.CATEGORY_PROGRESS, c.category)
        assertEquals(AgentStatusContent.COLOR_INDIGO, c.accentColor)
    }

    @Test
    fun running_defaults() {
        val c = AgentStatusContent.from(st(Status.RUNNING, title = "  ", steps = 0, action = "", started = null))
        assertEquals(AgentStatusContent.DEFAULT_TITLE, c.title)
        assertEquals(AgentStatusContent.DEFAULT_RUNNING_ACTION, c.text)
        assertEquals("执行中", c.statusBadge)
        assertEquals("执行中", c.subText)
        assertEquals("执行中", c.shortCriticalText)
        assertEquals(t0 + 60_000, c.chronometerBaseMs) // 没有开始时间时用最近更新时间
    }

    @Test
    fun running_taskLineSameAsAction_notDuplicated() {
        val c = AgentStatusContent.from(st(Status.RUNNING, action = "npm test", taskCmd = "npm test"))
        assertNull(c.taskLine)
        assertEquals("npm test\n第 3 步", c.bigText)
    }

    @Test
    fun waitingApproval_raisesImportance() {
        val c = AgentStatusContent.from(st(Status.WAITING_APPROVAL, action = "rm -rf build", pending = true, taskTitle = "x"))
        assertEquals("rm -rf build", c.text)
        assertEquals("待审批", c.statusBadge)
        assertNull(c.taskLine)
        assertEquals("待审批 · 第 3 步 · 轻点查看并确认", c.subText)
        assertEquals("rm -rf build\n第 3 步 · 轻点查看并确认", c.bigText)
        assertEquals("待确认", c.shortCriticalText)
        assertEquals(AgentStatusNotifier.CHANNEL_AGENT_STATUS_URGENT, c.channelId)
        assertTrue(c.urgent)
        assertTrue(c.ongoing)
        assertTrue(c.promotable)
        assertEquals(Progress.AWAITING_APPROVAL, c.progress)
        assertEquals(AgentStatusContent.COLOR_AMBER, c.accentColor)
    }

    @Test
    fun waitingApproval_emptyAction() {
        assertEquals(AgentStatusContent.DEFAULT_WAITING_ACTION, AgentStatusContent.from(st(Status.WAITING_APPROVAL, action = "")).text)
    }

    @Test
    fun runningWithPendingAction_treatedAsWaiting() {
        val c = AgentStatusContent.from(st(Status.RUNNING, pending = true))
        assertTrue(c.urgent)
        assertEquals(AgentStatusNotifier.CHANNEL_AGENT_STATUS_URGENT, c.channelId)
        assertEquals(Progress.AWAITING_APPROVAL, c.progress)
    }

    @Test
    fun completed_dismissable() {
        val c = AgentStatusContent.from(st(Status.COMPLETED, action = "", pending = true, tasks = 2))
        assertEquals(AgentStatusContent.DEFAULT_COMPLETED_ACTION, c.text)
        assertEquals("已完成", c.statusBadge)
        assertEquals("已完成 · 第 3 步", c.subText)
        assertEquals("已完成", c.shortCriticalText)
        assertFalse(c.ongoing)
        assertTrue(c.autoCancel)
        assertFalse(c.urgent)
        assertFalse(c.promotable)
        assertEquals(Progress.NONE, c.progress)
        assertNull(c.chronometerBaseMs)
        assertEquals(AgentStatusContent.ENDED_RETENTION_MS, c.timeoutAfterMs)
        assertEquals(AgentStatusContent.CATEGORY_STATUS, c.category)
        assertEquals(AgentStatusNotifier.CHANNEL_AGENT_STATUS, c.channelId)
        assertEquals(AgentStatusContent.COLOR_GREEN, c.accentColor)
    }

    @Test
    fun completed_withSummary() {
        assertEquals("登录页已改完", AgentStatusContent.from(st(Status.COMPLETED, action = "登录页已改完")).text)
    }

    @Test
    fun failed() {
        val c = AgentStatusContent.from(st(Status.FAILED, action = ""))
        assertEquals(AgentStatusContent.DEFAULT_FAILED_ACTION, c.text)
        assertEquals("执行出错", c.statusBadge)
        assertEquals("出错", c.shortCriticalText)
        assertFalse(c.ongoing)
        assertEquals(AgentStatusContent.ENDED_RETENTION_MS, c.timeoutAfterMs)
        assertEquals(AgentStatusContent.COLOR_RED, c.accentColor)
    }

    @Test
    fun cancelled_shortRetention() {
        val c = AgentStatusContent.from(st(Status.CANCELLED, action = "whatever"))
        assertEquals(AgentStatusContent.DEFAULT_CANCELLED_ACTION, c.text)
        assertEquals("已停止", c.statusBadge)
        assertEquals("已停止", c.shortCriticalText)
        assertFalse(c.ongoing)
        assertEquals(AgentStatusContent.CANCELLED_RETENTION_MS, c.timeoutAfterMs)
        assertEquals(AgentStatusContent.COLOR_GRAY, c.accentColor)
    }

    @Test
    fun syntheticOrUnsafeIds_openHome() {
        assertEquals("/", AgentStatusContent.from(st(Status.RUNNING, id = AgentStatusNotifier.OVERFLOW_SUMMARY_ID)).deepLinkPath)
        assertEquals("/", AgentStatusContent.from(st(Status.RUNNING, id = AgentStatusNotifier.TEST_ID_PREFIX + "1")).deepLinkPath)
        assertEquals("/", AgentStatusContent.from(st(Status.RUNNING, id = "../x")).deepLinkPath)
    }

    @Test
    fun shortCriticalText_isCompact() {
        val c = AgentStatusContent.from(st(Status.RUNNING, steps = Int.MAX_VALUE))
        assertTrue(c.shortCriticalText.length <= AgentStatusContent.MAX_SHORT_CRITICAL_TEXT_LEN)
        assertFalse(c.shortCriticalText.contains("重构登录")) // 状态栏胶囊不露对话标题
    }

    @Test
    fun fcmOrdering_usesServerClockOnly() {
        assertFalse(AgentStatusNotifier.isStaleFcm(null, null))
        assertFalse(AgentStatusNotifier.isStaleFcm(t0, null))       // 第一条
        assertFalse(AgentStatusNotifier.isStaleFcm(null, t0))       // 旧服务端不带 sentAt
        assertFalse(AgentStatusNotifier.isStaleFcm(t0 + 1, t0))
        assertFalse(AgentStatusNotifier.isStaleFcm(t0, t0))
        assertTrue(AgentStatusNotifier.isStaleFcm(t0 - 1, t0))
    }

    @Test
    fun awaitingApproval_helper() {
        assertTrue(AgentStatusContent.isAwaitingApproval(st(Status.WAITING_APPROVAL)))
        assertTrue(AgentStatusContent.isAwaitingApproval(st(Status.RUNNING, pending = true)))
        assertFalse(AgentStatusContent.isAwaitingApproval(st(Status.RUNNING)))
        assertFalse(AgentStatusContent.isAwaitingApproval(st(Status.FAILED, pending = true)))
    }
}
