package com.antigravity.mobile.push

import com.antigravity.mobile.push.AgentStatusNotifier.Status
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** FCM data 消息解析（看板 #4 / docs/android-fcm-push.md）。 */
class PushPayloadTest {
    private val now = 1_765_000_000_000L

    private fun alert(data: Map<String, String>) = PushPayload.parse(data, now) as PushPayload.Alert
    private fun status(data: Map<String, String>) = PushPayload.parse(data, now) as PushPayload.StatusUpdate

    @Test
    fun alert_allFields() {
        val a = alert(
            mapOf(
                "type" to "alert",
                "conversationId" to "abc-123",
                "url" to "/c/abc-123",
                "sentAt" to "1765000001234",
                "title" to "等待批准",
                "body" to "rm -rf build",
                "tag" to "cascade-abc-123",
                "interruptionLevel" to "time-sensitive",
                "status" to "WAITING_APPROVAL",
            ),
        )
        assertEquals("abc-123", a.conversationId)
        assertEquals("/c/abc-123", a.url)
        assertEquals(1_765_000_001_234L, a.sentAtMs)
        assertEquals("等待批准", a.title)
        assertEquals("rm -rf build", a.body)
        assertEquals("cascade-abc-123", a.tag)
        assertTrue(a.timeSensitive)
        assertEquals(Status.WAITING_APPROVAL, a.status)
    }

    @Test
    fun alert_activeAndEmptyInterruptionLevel_areNormal() {
        val base = mapOf("type" to "alert", "conversationId" to "x", "title" to "t", "body" to "b")
        assertFalse(alert(base + ("interruptionLevel" to "active")).timeSensitive)
        assertFalse(alert(base + ("interruptionLevel" to "")).timeSensitive)
        assertFalse(alert(base).timeSensitive)
        assertTrue(alert(base + ("interruptionLevel" to "TIME-SENSITIVE")).timeSensitive)
    }

    @Test
    fun alert_completedAndFailedStatus_unknownStatusIgnored() {
        val base = mapOf("type" to "alert", "title" to "t")
        assertEquals(Status.COMPLETED, alert(base + ("status" to "COMPLETED")).status)
        assertEquals(Status.FAILED, alert(base + ("status" to "failed")).status)
        assertNull(alert(base + ("status" to "WEIRD")).status)
        assertNull(alert(base).status)
    }

    @Test
    fun alert_missingFields_fallBack() {
        val a = alert(mapOf("type" to "alert"))
        assertEquals("", a.conversationId)
        assertEquals("/", a.url)
        assertNull(a.sentAtMs)
        assertEquals(PushPayload.DEFAULT_ALERT_TITLE, a.title)
        assertEquals(PushPayload.DEFAULT_ALERT_BODY, a.body)
        assertEquals(PushPayload.DEFAULT_ALERT_TAG, a.tag)
        assertFalse(a.timeSensitive)
        assertNull(a.status)
    }

    @Test
    fun alert_titleOnly_keepsEmptyBody() {
        val a = alert(mapOf("type" to "alert", "title" to "任务完成"))
        assertEquals("任务完成", a.title)
        assertEquals("", a.body)
    }

    @Test
    fun alert_missingTag_derivedFromConversation() {
        assertEquals("cascade-abc", alert(mapOf("type" to "alert", "conversationId" to "abc", "title" to "t")).tag)
    }

    @Test
    fun alert_missingConversationId_derivedFromUrl() {
        val a = alert(mapOf("type" to "alert", "url" to "/c/xyz?from=push", "title" to "t"))
        assertEquals("xyz", a.conversationId)
        assertEquals("/c/xyz?from=push", a.url)
    }

    @Test
    fun alert_unsafeUrl_fallsBackToConversationPath() {
        val base = mapOf("type" to "alert", "conversationId" to "abc", "title" to "t")
        assertEquals("/c/abc", alert(base + ("url" to "//evil.example.com/x")).url)
        assertEquals("/c/abc", alert(base + ("url" to "https://evil.example.com")).url)
        assertEquals("/c/abc", alert(base + ("url" to "/__agy/login?t=1")).url)
        assertEquals("/", alert(mapOf("type" to "alert", "url" to "//evil", "title" to "t")).url)
    }

    @Test
    fun alert_serverTestPush() {
        val a = alert(mapOf("type" to "alert", "tag" to "agy-fcm-test", "url" to "/", "title" to "测试", "body" to "ok", "sentAt" to "1765000000000"))
        assertEquals("agy-fcm-test", a.tag)
        assertEquals("/", a.url)
    }

    @Test
    fun status_allFields() {
        val s = status(
            mapOf(
                "type" to "status",
                "conversationId" to "abc",
                "url" to "/c/abc",
                "sentAt" to "1765000005000",
                "conversationTitle" to "重构登录",
                "status" to "WAITING_APPROVAL",
                "stepCount" to "7",
                "latestAction" to "git push",
                "hasPendingAction" to "true",
            ),
        )
        assertEquals("abc", s.conversationId)
        assertEquals("/c/abc", s.url)
        assertEquals(1_765_000_005_000L, s.sentAtMs)
        val st = s.status
        assertEquals("abc", st.cascadeId)
        assertEquals("重构登录", st.conversationTitle)
        assertEquals(Status.WAITING_APPROVAL, st.status)
        assertEquals(7, st.stepCount)
        assertEquals("git push", st.latestAction)
        assertTrue(st.hasPendingAction)
        assertEquals(1_765_000_005_000L, st.lastUpdatedMs)
        assertNull(st.startedAtMs)
    }

    @Test
    fun status_everyWireValue() {
        for (s in Status.entries) {
            val p = status(mapOf("type" to "status", "conversationId" to "c", "status" to s.wire))
            assertEquals(s, p.status.status)
        }
        assertTrue(Status.COMPLETED.isEnded && Status.FAILED.isEnded && Status.CANCELLED.isEnded)
        assertFalse(Status.RUNNING.isEnded || Status.WAITING_APPROVAL.isEnded)
    }

    @Test
    fun status_missingFields_defaults() {
        val s = status(mapOf("type" to "status", "conversationId" to "abc"))
        val st = s.status
        assertEquals("/c/abc", s.url)
        assertEquals("", st.conversationTitle)
        assertEquals(Status.RUNNING, st.status)
        assertEquals(0, st.stepCount)
        assertEquals("", st.latestAction)
        assertFalse(st.hasPendingAction)
        assertEquals(now, st.lastUpdatedMs)
        assertNull(s.sentAtMs)
    }

    @Test
    fun status_tolerantValues() {
        val base = mapOf("type" to "status", "conversationId" to "abc")
        assertEquals(0, status(base + ("stepCount" to "abc")).status.stepCount)
        assertEquals(0, status(base + ("stepCount" to "-3")).status.stepCount)
        assertEquals(4, status(base + ("stepCount" to "4.0")).status.stepCount)
        assertEquals(Status.RUNNING, status(base + ("status" to "WEIRD")).status.status)
        assertEquals(Status.COMPLETED, status(base + ("status" to "completed")).status.status)
        assertTrue(status(base + ("hasPendingAction" to "TRUE")).status.hasPendingAction)
        assertTrue(status(base + ("hasPendingAction" to "1")).status.hasPendingAction)
        assertFalse(status(base + ("hasPendingAction" to "no")).status.hasPendingAction)
        assertEquals("旧标题", status(base + ("title" to "旧标题")).status.conversationTitle)
    }

    @Test
    fun status_conversationFromUrl_orRejected() {
        assertEquals("zz", status(mapOf("type" to "status", "url" to "/c/zz")).status.cascadeId)
        assertNull(PushPayload.parse(mapOf("type" to "status", "status" to "RUNNING"), now))
        assertNull(PushPayload.parse(mapOf("type" to "status", "url" to "/"), now))
    }

    @Test
    fun missingType_inferred() {
        assertTrue(PushPayload.parse(mapOf("title" to "t", "body" to "b"), now) is PushPayload.Alert)
        assertTrue(PushPayload.parse(mapOf("conversationId" to "c", "status" to "RUNNING"), now) is PushPayload.StatusUpdate)
    }

    @Test
    fun unknownOrEmpty_isNull() {
        assertNull(PushPayload.parse(null, now))
        assertNull(PushPayload.parse(emptyMap(), now))
        assertNull(PushPayload.parse(mapOf("type" to "ping"), now))
        assertNull(PushPayload.parse(mapOf("foo" to "bar"), now))
    }

    @Test
    fun epochParsing() {
        assertEquals(1_765_000_000_000L, PushPayload.parseEpochMs("1765000000000"))
        assertEquals(1_765_000_000_000L, PushPayload.parseEpochMs("1765000000"))
        assertEquals(1_765_000_000_500L, PushPayload.parseEpochMs("1765000000.5"))
        assertEquals(((700_000_000.0 + 978_307_200.0) * 1000).toLong(), PushPayload.flexibleEpochMs(700_000_000.0))
        assertNull(PushPayload.parseEpochMs("abc"))
        assertNull(PushPayload.parseEpochMs("0"))
        assertNull(PushPayload.parseEpochMs(null))
    }

    @Test
    fun conversationPathHelpers() {
        assertEquals("abc", PushPayload.conversationIdFromPath("/c/abc"))
        assertEquals("abc", PushPayload.conversationIdFromPath("/c/abc/steps#3"))
        assertNull(PushPayload.conversationIdFromPath("/"))
        assertNull(PushPayload.conversationIdFromPath("/c/"))
        assertNull(PushPayload.conversationIdFromPath("/c/a%2Fb"))
        assertEquals("/c/abc", PushPayload.defaultPath("abc"))
        assertEquals("/", PushPayload.defaultPath(""))
        assertEquals("/", PushPayload.defaultPath("../x"))
        assertEquals("/", PushPayload.defaultPath(null))
    }
}
