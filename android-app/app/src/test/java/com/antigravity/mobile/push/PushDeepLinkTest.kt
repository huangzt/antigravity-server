package com.antigravity.mobile.push

import com.antigravity.mobile.model.AgyEndpoints
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** 深链 sanitize（与 iOS AppDelegate 规则一致并加固）以及 push 原生 HTTP 的纯函数。 */
class PushDeepLinkTest {
    private fun s(raw: String?) = PushManager.sanitizeDeepLinkPath(raw)

    @Test
    fun accepts_inSitePaths() {
        assertEquals("/", s("/"))
        assertEquals("/c/abc", s("/c/abc"))
        assertEquals("/c/abc", s("  /c/abc \n"))
        assertEquals("/c/abc?from=push#step-3", s("/c/abc?from=push#step-3"))
        assertEquals("/settings/notifications", s("/settings/notifications"))
    }

    @Test
    fun rejects_iosRules() {
        assertNull(s(null))
        assertNull(s(""))
        assertNull(s("   "))
        assertNull(s("c/abc"))
        assertNull(s("//evil.example.com/c/abc"))
        assertNull(s("/__agy/login?t=abc"))
        assertNull(s("/__agy/api/push/fcm/test"))
        assertNull(s("https://evil.example.com/"))
        assertNull(s("javascript:alert(1)"))
    }

    @Test
    fun rejects_bypassTricks() {
        assertNull(s("/\\evil.example.com"))
        assertNull(s("/%2F%2Fevil.example.com"))
        assertNull(s("/%2f/evil.example.com"))
        assertNull(s("/%5F%5Fagy/login"))
        assertNull(s("/__AGY/login".replace("AGY", "agy").replace("__agy", "%5f%5fAGY")))
        assertNull(s("/c/../__agy/login"))
        assertNull(s("/c/%2E%2E/__agy/login"))
        assertNull(s("/c/a b"))
        assertNull(s("/c/a\tb"))
        assertNull(s("/c/a\u0000b"))
        assertNull(s("/%5Cevil"))
        assertNull(s("/%zz"))
        assertNull(s("/" + "a".repeat(3000)))
    }

    @Test
    fun queryCanMentionInternalPrefix() {
        // 只校验路径部分；查询参数里出现 /__agy/ 不影响
        assertEquals("/c/abc?next=%2F__agy%2Fx", s("/c/abc?next=%2F__agy%2Fx"))
    }

    @Test
    fun constantsMatchContract() {
        assertEquals("url", PushManager.EXTRA_DEEP_LINK)
        assertEquals("agy_alerts", PushManager.CHANNEL_ALERTS)
        assertEquals("agy_agent_status", AgentStatusNotifier.CHANNEL_AGENT_STATUS)
        assertTrue(PushManager.CHANNEL_ALERTS_URGENT != PushManager.CHANNEL_ALERTS)
        assertTrue(AgentStatusNotifier.CHANNEL_AGENT_STATUS_URGENT != AgentStatusNotifier.CHANNEL_AGENT_STATUS)
    }

    @Test
    fun extractCookie() {
        assertEquals("xyz", PushHttp.extractCookie("a=1; agy_session=xyz; b=2", "agy_session"))
        assertEquals("v", PushHttp.extractCookie("agy_session_old=1; agy_session=v", "agy_session"))
        assertEquals("a=b", PushHttp.extractCookie("agy_session=a=b", "agy_session"))
        assertNull(PushHttp.extractCookie("agy_session=", "agy_session"))
        assertNull(PushHttp.extractCookie("other=1", "agy_session"))
        assertNull(PushHttp.extractCookie(null, "agy_session"))
        assertNull(PushHttp.extractCookie("", "agy_session"))
    }

    @Test
    fun publicCleartext_blockedWithoutNetwork() = runBlocking {
        for (origin in listOf("http://example.com", "http://agy.example.com:8080/", "HTTP://Example.COM")) {
            val g = PushHttp.get(origin, AgyEndpoints.PUSH_CONFIG)
            assertTrue(origin, g.blocked)
            assertFalse(g.isSuccess)
            assertEquals(0, g.code)
            val p = PushHttp.postJson(origin, AgyEndpoints.FCM_REGISTER, JSONObject().put("token", "t"))
            assertTrue(origin, p.blocked)
            assertEquals(PushHttp.MSG_CLEARTEXT_BLOCKED, PushHttp.describeFailure(p, "x"))
        }
        // 非 http/https 也不发
        assertTrue(PushHttp.get("ftp://192.168.1.2", "/").blocked)
    }

    @Test
    fun publicCleartext_registerAndUnregisterRefused() = runBlocking {
        val r = PushManager.registerWithServer("http://example.com", "tok", "Pixel 8")
        assertFalse(r.ok)
        assertFalse(r.configured)
        assertEquals(PushHttp.MSG_CLEARTEXT_BLOCKED, r.error)
        assertEquals(PushHttp.MSG_CLEARTEXT_BLOCKED, PushManager.state.value.registrationError)
        assertFalse(PushManager.unregisterFromServer("http://example.com", "tok"))
    }

    @Test
    fun describeFailure_userFacingChinese() {
        assertEquals(
            "连不上服务器，请检查网络后重试",
            PushHttp.describeFailure(PushHttp.Response(0, "", "timeout"), "x"),
        )
        assertEquals(
            "登录已失效，请在页面里重新登录后再试",
            PushHttp.describeFailure(PushHttp.Response(401, "", null), "x"),
        )
        assertEquals(
            "登录已失效，请在页面里重新登录后再试",
            PushHttp.describeFailure(PushHttp.Response(302, "", null), "x"),
        )
        assertEquals(
            "FCM not configured",
            PushHttp.describeFailure(PushHttp.Response(502, "{\"error\":\"FCM not configured\"}", null), "x"),
        )
        assertEquals(
            "测试通知发送失败（服务器返回 500）",
            PushHttp.describeFailure(PushHttp.Response(500, "oops", null), "测试通知发送失败"),
        )
    }
}
