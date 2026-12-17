package com.antigravity.mobile.web

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** 验证 origin 白名单、站外链接分流、主文档明文 HTTP 拦截与注入脚本生成。 */
class WebPolicyTest {

    private val trusted = listOf(
        "https://agy.example.com",
        "https://mac.example.com:8444",
        "http://192.168.1.8:8080",
        "http://studio.local:8765",
    )

    @Test
    fun originNormalizationDropsDefaultPortsAndNormalizesCase() {
        assertEquals("https://agy.example.com", WebPolicy.originOf("HTTPS://AGY.EXAMPLE.COM:443/c/123?foo=1"))
        assertEquals("http://192.168.1.8", WebPolicy.originOf("http://192.168.1.8:80/"))
        assertEquals("http://192.168.1.8:8080", WebPolicy.originOf("http://192.168.1.8:8080/c/abc"))
        assertNull(WebPolicy.originOf("javascript:alert(1)"))
        assertNull(WebPolicy.originOf("antigravity://c/123"))
        assertNull(WebPolicy.originOf(""))
    }

    @Test
    fun trustedOriginWhitelistMatchesOnlyConfiguredOrigins() {
        assertTrue(WebPolicy.isTrustedOrigin("https://agy.example.com/c/abc", trusted))
        assertTrue(WebPolicy.isTrustedOrigin("HTTPS://AGY.EXAMPLE.COM:443/", trusted))
        assertTrue(WebPolicy.isTrustedOrigin("https://mac.example.com:8444/__agy/login", trusted))
        assertTrue(WebPolicy.isTrustedOrigin("http://192.168.1.8:8080/c/1", trusted))

        // 不同端口、子域名、协议、第三方网站均不受信
        assertFalse(WebPolicy.isTrustedOrigin("https://agy.example.com:8444/", trusted))
        assertFalse(WebPolicy.isTrustedOrigin("https://evil.agy.example.com/", trusted))
        assertFalse(WebPolicy.isTrustedOrigin("http://agy.example.com/", trusted))
        assertFalse(WebPolicy.isTrustedOrigin("https://github.com/AFSlayer", trusted))
        assertFalse(WebPolicy.isTrustedOrigin("https://agy.example.com/", emptyList()))
    }

    @Test
    fun mainFrameCleartextAllowsOnlyLanAndHttps() {
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("https://agy.example.com/c/1"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("http://192.168.1.8:8080/c/1"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("http://10.0.0.5:8080/"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("http://172.16.2.3:8080/"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("http://100.64.1.2:8080/"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("http://localhost:8080/"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("http://studio.local:8080/"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("http://mymac:8080/"))
        assertTrue(WebPolicy.isMainFrameCleartextAllowed("about:blank"))

        // 公网明文与伪装成局域网前缀的公网域名全部拦截
        assertFalse(WebPolicy.isMainFrameCleartextAllowed("http://agy.example.com/"))
        assertFalse(WebPolicy.isMainFrameCleartextAllowed("http://10.evil.com/"))
        assertFalse(WebPolicy.isMainFrameCleartextAllowed("http://192.168.attacker.net/"))
        assertFalse(WebPolicy.isMainFrameCleartextAllowed("http://172.32.0.1/"))
        assertFalse(WebPolicy.isMainFrameCleartextAllowed("ftp://192.168.1.8/file"))
    }

    @Test
    fun navigationDecisionRoutesTrustedExternalCleartextAndDeepLinks() {
        assertEquals(
            WebPolicy.NavigationDecision.ALLOW,
            WebPolicy.decideNavigation("https://agy.example.com/c/42", trusted),
        )
        assertEquals(
            WebPolicy.NavigationDecision.ALLOW,
            WebPolicy.decideNavigation("http://192.168.1.8:8080/c/42", trusted),
        )
        assertEquals(
            WebPolicy.NavigationDecision.OPEN_EXTERNAL,
            WebPolicy.decideNavigation("https://github.com/AFSlayer/antigravity-server", trusted),
        )
        assertEquals(
            WebPolicy.NavigationDecision.OPEN_EXTERNAL,
            WebPolicy.decideNavigation("https://agy.example.com/docs", trusted, isNewWindow = true),
        )
        assertEquals(
            WebPolicy.NavigationDecision.OPEN_EXTERNAL,
            WebPolicy.decideNavigation("mailto:test@example.com", trusted),
        )
        assertEquals(
            WebPolicy.NavigationDecision.BLOCK_CLEARTEXT,
            WebPolicy.decideNavigation("http://agy.example.com/c/42", trusted),
        )
        assertEquals(
            WebPolicy.NavigationDecision.BLOCK_CLEARTEXT,
            WebPolicy.decideNavigation("http://10.evil.com/login", trusted),
        )
        assertEquals(
            WebPolicy.NavigationDecision.HANDLE_DEEP_LINK,
            WebPolicy.decideNavigation("antigravity://c/abc-123", trusted),
        )
    }

    @Test
    fun inPlaceNavigateAndEnrollmentScriptsSafelyEscapeInputs() {
        val navScript = WebPolicy.buildInPlaceNavigateScript("/c/conv-123?tab=1")
        assertTrue(navScript.contains("window.__agyRouter"))
        assertTrue(navScript.contains("/c/conv-123?tab=1"))
        assertTrue(navScript.contains("cascadeId"))

        val enrollScript = WebPolicy.buildAutoSubmitEnrollmentScript("tok\"'\\123")
        assertTrue(enrollScript.contains("""form[action="/__agy/login"]"""))
        assertTrue(enrollScript.contains("form.submit()"))
        // 确认经过 JSONObject.quote 转义，不会破坏 JS 字符串字面量
        assertTrue(enrollScript.contains("""\"'\\123"""))
    }
}
