package com.antigravity.mobile.push

import com.antigravity.mobile.push.AgentStatusNotifier.Status
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** GET /__agy/api/push/apns/live-activity/active 响应解析（字段与缺省值对照 AgentActivityAttributes.ContentState）。 */
class PushActiveSnapshotTest {
    private val now = 1_765_000_000_000L

    @Test
    fun fullState() {
        val json = """
            {"ok":true,"activities":[{"cascadeId":"abc","state":{
              "conversationTitle":"重构登录","status":"WAITING_APPROVAL","stepCount":5,
              "latestAction":"git push","runningTaskCount":2,"activeTaskTitle":"构建",
              "activeTaskCommand":"./gradlew build","hasPendingAction":true,
              "startedAt":1765000000,"lastUpdated":1765000060.5}}]}
        """.trimIndent()
        val list = ActiveSnapshotParser.parse(json, now)!!
        assertEquals(1, list.size)
        val s = list[0]
        assertEquals("abc", s.cascadeId)
        assertEquals("重构登录", s.conversationTitle)
        assertEquals(Status.WAITING_APPROVAL, s.status)
        assertEquals(5, s.stepCount)
        assertEquals("git push", s.latestAction)
        assertEquals(2, s.runningTaskCount)
        assertEquals("构建", s.activeTaskTitle)
        assertEquals("./gradlew build", s.activeTaskCommand)
        assertTrue(s.hasPendingAction)
        assertEquals(1_765_000_000_000L, s.startedAtMs)
        assertEquals(1_765_000_060_500L, s.lastUpdatedMs)
    }

    @Test
    fun missingFields_useIosDefaults() {
        val list = ActiveSnapshotParser.parse("""{"ok":true,"activities":[{"cascadeId":"x","state":{}}]}""", now)!!
        val s = list.single()
        assertEquals("", s.conversationTitle)
        assertEquals(Status.RUNNING, s.status)
        assertEquals(1, s.stepCount)
        assertEquals(AgentStatusContent.DEFAULT_RUNNING_ACTION, s.latestAction)
        assertEquals(0, s.runningTaskCount)
        assertNull(s.activeTaskTitle)
        assertNull(s.activeTaskCommand)
        assertFalse(s.hasPendingAction)
        assertNull(s.startedAtMs)
        assertEquals(now, s.lastUpdatedMs)
    }

    @Test
    fun overflowSummaryAndOrderKept_badItemsSkipped() {
        val json = """{"ok":true,"activities":[
            {"cascadeId":"a","state":{"status":"RUNNING"}},
            {"cascadeId":"","state":{"status":"RUNNING"}},
            {"cascadeId":"b"},
            {"cascadeId":"__agy_overflow_summary__","state":{"status":"RUNNING","activeTaskTitle":null}}]}"""
        val ids = ActiveSnapshotParser.parse(json, now)!!.map { it.cascadeId }
        assertEquals(listOf("a", AgentStatusNotifier.OVERFLOW_SUMMARY_ID), ids)
        assertNull(ActiveSnapshotParser.parse(json, now)!![1].activeTaskTitle)
    }

    @Test
    fun emptyOrInvalid() {
        assertEquals(emptyList<Any>(), ActiveSnapshotParser.parse("""{"ok":true,"activities":[]}""", now))
        assertEquals(emptyList<Any>(), ActiveSnapshotParser.parse("""{"ok":true}""", now))
        assertNull(ActiveSnapshotParser.parse("""{"ok":false,"activities":[]}""", now))
        assertNull(ActiveSnapshotParser.parse("""{"error":"x"}""", now))
        assertNull(ActiveSnapshotParser.parse("<html>login</html>", now))
        assertNull(ActiveSnapshotParser.parse("", now))
        assertNull(ActiveSnapshotParser.parse(null, now))
    }
}
