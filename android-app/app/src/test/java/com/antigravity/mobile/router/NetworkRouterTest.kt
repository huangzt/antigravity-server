package com.antigravity.mobile.router

import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.model.RouteOrigin
import com.antigravity.mobile.model.RouteProbeResult
import com.antigravity.mobile.model.ServerConfig
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Collections

class NetworkRouterTest {

    private fun ok(origin: String, kind: RouteKind, ms: Int) = RouteProbeResult(origin, kind, true, ms)
    private fun down(origin: String, kind: RouteKind) = RouteProbeResult(origin, kind, false, null)

    /** 假探测：按表返回结果，并记下收到的超时。 */
    private class FakeProbe(private val table: Map<String, Int?>) {
        val timeouts: MutableMap<String, Long> = Collections.synchronizedMap(mutableMapOf())
        val fn: ProbeFn = { origin, kind, timeout ->
            timeouts[origin] = timeout
            val ms = table[origin]
            if (ms != null) delay(ms.toLong() / 10)
            RouteProbeResult(origin, kind, ms != null, ms)
        }
    }

    // ---- 超时

    @Test fun timeoutsMatchIos() {
        assertEquals(600L, NetworkRouter.timeoutFor(RouteOrigin("http://192.168.1.8:8080", RouteKind.LAN)))
        assertEquals(900L, NetworkRouter.timeoutFor(RouteOrigin("https://mac.local", RouteKind.LAN)))
        assertEquals(2500L, NetworkRouter.timeoutFor(RouteOrigin("https://agy.example.com", RouteKind.PUBLIC_DOMAIN)))
    }

    // ---- 选线优先级

    @Test fun preferLanPicksFastestReachableLanAndProbesConcurrently() = runBlocking {
        val cfg = ServerConfig(
            publicURL = "https://agy.example.com",
            lanURLs = listOf("http://192.168.1.8:8080", "http://10.0.0.2:8080", "http://192.168.1.99"),
            preferLAN = true,
        )
        val fake = FakeProbe(mapOf(
            "http://192.168.1.8:8080" to 40,
            "http://10.0.0.2:8080" to 12,
            "https://agy.example.com" to 5,
        ))
        val sel = NetworkRouter.findBestRoute(cfg, fake.fn)
        assertEquals("http://10.0.0.2:8080", sel.selected?.origin)
        assertEquals(
            listOf("http://10.0.0.2:8080", "http://192.168.1.8:8080", "http://192.168.1.99", "https://agy.example.com"),
            sel.results.map { it.origin },
        )
        assertEquals(600L, fake.timeouts["http://192.168.1.8:8080"])
        assertEquals(2500L, fake.timeouts["https://agy.example.com"])
        assertEquals(4, fake.timeouts.size)
    }

    @Test fun httpsLanRanksAheadOfFasterHttpLan() {
        val ordered = NetworkRouter.sortResults(listOf(
            ok("https://agy.example.com", RouteKind.PUBLIC_DOMAIN, 3),
            ok("http://192.168.1.8:8080", RouteKind.LAN, 5),
            ok("https://mac.local:8443", RouteKind.LAN, 50),
            down("http://10.0.0.2", RouteKind.LAN),
        ))
        assertEquals(
            listOf("https://mac.local:8443", "http://192.168.1.8:8080", "http://10.0.0.2", "https://agy.example.com"),
            ordered.map { it.origin },
        )
        assertEquals("https://mac.local:8443", NetworkRouter.selectBest(true, ordered)?.origin)
    }

    @Test fun preferLanOffPicksPublicWhenReachable() {
        val ordered = NetworkRouter.sortResults(listOf(
            ok("http://192.168.1.8", RouteKind.LAN, 2),
            ok("https://agy.example.com", RouteKind.PUBLIC_DOMAIN, 80),
        ))
        assertEquals("https://agy.example.com", NetworkRouter.selectBest(false, ordered)?.origin)
    }

    @Test fun fallsBackToLanWhenPublicDown() {
        val ordered = NetworkRouter.sortResults(listOf(
            ok("http://192.168.1.8", RouteKind.LAN, 2),
            down("https://agy.example.com", RouteKind.PUBLIC_DOMAIN),
        ))
        assertEquals("http://192.168.1.8", NetworkRouter.selectBest(false, ordered)?.origin)
    }

    @Test fun publicWhenLanDownEvenIfPreferLan() = runBlocking {
        val cfg = ServerConfig(publicURL = "https://agy.example.com", lanURLs = listOf("http://192.168.1.8"))
        val sel = NetworkRouter.findBestRoute(cfg, FakeProbe(mapOf("https://agy.example.com" to 30)).fn)
        assertEquals("https://agy.example.com", sel.selected?.origin)
        assertEquals(RouteKind.PUBLIC_DOMAIN, sel.selected?.kind)
    }

    @Test fun nothingReachableSelectsNull() = runBlocking {
        val cfg = ServerConfig(publicURL = "https://agy.example.com", lanURLs = listOf("http://192.168.1.8"))
        val sel = NetworkRouter.findBestRoute(cfg, FakeProbe(emptyMap()).fn)
        assertNull(sel.selected)
        assertEquals(2, sel.results.size)
    }

    @Test fun emptyConfigReturnsEmptySelection() = runBlocking {
        val sel = NetworkRouter.findBestRoute(ServerConfig(), FakeProbe(emptyMap()).fn)
        assertNull(sel.selected)
        assertTrue(sel.results.isEmpty())
    }

    // ---- 是否切换（iOS evaluateAndConnect 的 shouldSwitch）

    @Test fun shouldSwitchRules() {
        val lanHttp = ok("http://192.168.1.8", RouteKind.LAN, 3)
        val lanHttps = ok("https://mac.local", RouteKind.LAN, 3)
        val pub = ok("https://agy.example.com", RouteKind.PUBLIC_DOMAIN, 30)
        // 强制 / 当前已挂 → 切
        assertTrue(NetworkRouter.shouldSwitch(true, true, true, pub, "http://192.168.1.8", RouteKind.LAN))
        assertTrue(NetworkRouter.shouldSwitch(false, false, false, pub, "http://192.168.1.8", RouteKind.LAN))
        // 在公网、局域网优先、目标局域网 → 切
        assertTrue(NetworkRouter.shouldSwitch(false, true, true, lanHttp, "https://agy.example.com", RouteKind.PUBLIC_DOMAIN))
        // 关掉局域网优先 → 不切
        assertFalse(NetworkRouter.shouldSwitch(false, true, false, lanHttp, "https://agy.example.com", RouteKind.PUBLIC_DOMAIN))
        // HTTP 局域网 → HTTPS 局域网升级 → 切
        assertTrue(NetworkRouter.shouldSwitch(false, true, true, lanHttps, "http://192.168.1.8", RouteKind.LAN))
        // 局域网之间同协议 → 不切
        assertFalse(NetworkRouter.shouldSwitch(false, true, true, lanHttp, "http://10.0.0.2", RouteKind.LAN))
        // 当前在局域网且活着、目标是公网 → 不切
        assertFalse(NetworkRouter.shouldSwitch(false, true, true, pub, "http://192.168.1.8", RouteKind.LAN))
    }

    @Test fun needsReloadAfterFailureOnlyForSameOrigin() {
        // 冷启动 initialUrl 失败 → 同源恢复可达 → 要重新加载
        assertTrue(NetworkRouter.needsReloadAfterFailure("http://192.168.1.8:8080/c/abc", "http://192.168.1.8:8080"))
        assertTrue(NetworkRouter.needsReloadAfterFailure("HTTPS://AGY.example.com:443/", "https://agy.example.com"))
        // 失败的是别的线路 / 没有失败 / 失败 URL 不是 http(s) → 不需要
        assertFalse(NetworkRouter.needsReloadAfterFailure("https://agy.example.com/c/abc", "http://192.168.1.8:8080"))
        assertFalse(NetworkRouter.needsReloadAfterFailure(null, "http://192.168.1.8:8080"))
        assertFalse(NetworkRouter.needsReloadAfterFailure("about:blank", "http://192.168.1.8:8080"))
    }

    // ---- 局域网地址同步

    @Test fun parseDiscoveredRoutesFiltersInvalid() {
        val json = """{"endpoints":[{"url":"http://192.168.1.20:8080","kind":"lan"},{"url":""},{"kind":"vpn"},
            {"url":"http://100.64.0.3:8080","kind":"vpn"},{"url":"https://agy.example.com"}]}"""
        val r = NetworkRouter.parseDiscoveredRoutes(json)
        assertEquals(
            listOf(
                NetworkRouter.DiscoveredRoute("http://192.168.1.20:8080", "lan"),
                NetworkRouter.DiscoveredRoute("http://100.64.0.3:8080", "vpn"),
                NetworkRouter.DiscoveredRoute("https://agy.example.com", ""),
            ),
            r,
        )
        assertTrue(NetworkRouter.parseDiscoveredRoutes("{}").isEmpty())
        assertTrue(NetworkRouter.parseDiscoveredRoutes("not json").isEmpty())
    }

    @Test fun mergeDiscoveredRoutesFollowsIosOrdering() {
        val cfg = ServerConfig(publicURL = "", lanURLs = listOf("http://192.168.1.8:8080"))
        val merged = NetworkRouter.mergeDiscoveredRoutes(cfg, listOf(
            NetworkRouter.DiscoveredRoute("http://192.168.1.8:8080/", "lan"),   // 已有（规范化后相同）
            NetworkRouter.DiscoveredRoute("http://10.0.0.5:8080", "lan"),       // HTTP → 追加
            NetworkRouter.DiscoveredRoute("https://mac.tail.ts.net", "vpn"),    // HTTPS + vpn → 插到最前
            NetworkRouter.DiscoveredRoute("https://agy.example.com", "public"), // 公网为空 → 填入
            NetworkRouter.DiscoveredRoute("https://other.example.com", "public"),// 公网已填 → 忽略
            NetworkRouter.DiscoveredRoute("ftp://bad", "lan"),                  // 无效 → 忽略
        ))!!
        assertEquals(listOf("https://mac.tail.ts.net", "http://192.168.1.8:8080", "http://10.0.0.5:8080"), merged.lanURLs)
        assertEquals("https://agy.example.com", merged.publicURL)
    }

    @Test fun mergeDiscoveredRoutesReturnsNullWhenUnchanged() {
        val cfg = ServerConfig(publicURL = "https://agy.example.com", lanURLs = listOf("http://192.168.1.8:8080"))
        assertNull(NetworkRouter.mergeDiscoveredRoutes(cfg, emptyList()))
        assertNull(NetworkRouter.mergeDiscoveredRoutes(cfg, listOf(
            NetworkRouter.DiscoveredRoute("192.168.1.8:8080", ""),
            NetworkRouter.DiscoveredRoute("https://x.example.com", "public"),
        )))
    }

    @Test fun probeRefusesPublicCleartextWithoutNetwork() = runBlocking {
        val started = System.nanoTime()
        val r = NetworkRouter.probe("http://agy.example.com", RouteKind.PUBLIC_DOMAIN, 2500)
        assertFalse(r.reachable)
        assertNull(r.latencyMs)
        assertTrue((System.nanoTime() - started) / 1_000_000 < 200) // 直接拒绝，不发请求
    }

    @Test fun mergeUpgradesDiscoveredPublicHttp() {
        val merged = NetworkRouter.mergeDiscoveredRoutes(ServerConfig(), listOf(
            NetworkRouter.DiscoveredRoute("http://agy.example.com", "public"),
            NetworkRouter.DiscoveredRoute("http://mac.example.com:8080", "vpn"),
            NetworkRouter.DiscoveredRoute("http://192.168.1.8:8080", "lan"),
        ))!!
        assertEquals("https://agy.example.com", merged.publicURL)
        assertEquals(listOf("https://mac.example.com:8080", "http://192.168.1.8:8080"), merged.lanURLs)
    }

    @Test fun mergeTreatsLanLookingHostAsLanEvenWithoutKind() {
        val merged = NetworkRouter.mergeDiscoveredRoutes(ServerConfig(publicURL = "https://agy.example.com"),
            listOf(NetworkRouter.DiscoveredRoute("http://172.16.0.9:8080", "")))!!
        assertEquals(listOf("http://172.16.0.9:8080"), merged.lanURLs)
    }

    @Test fun mergeDiscoveredRoutesPrunesStaleAutoLanButKeepsManualHttpsAndActive() {
        val cfg = ServerConfig(
            publicURL = "https://mac.example.com:8444",
            lanURLs = listOf(
                "https://lan.example.com:8443",
                "http://192.168.1.19:8765",  // 手动添加，需保留
                "http://172.20.10.2:8765",   // 过期热点 DHCP，应自动清理
                "http://172.16.100.30:8765", // 过期公司 DHCP，应自动清理
                "http://192.168.3.99:8765",  // 当前活跃连接，需保留
            ),
            manualLANURLs = listOf("http://192.168.1.19:8765"),
        )
        val merged = NetworkRouter.mergeDiscoveredRoutes(
            config = cfg,
            discovered = listOf(
                NetworkRouter.DiscoveredRoute("https://lan.example.com:8443", "lan"),
                NetworkRouter.DiscoveredRoute("http://192.168.3.21:8765", "lan"),
            ),
            activeOrigin = "http://192.168.3.99:8765",
        )!!
        assertEquals(
            listOf(
                "https://lan.example.com:8443",
                "http://192.168.1.19:8765",
                "http://192.168.3.99:8765",
                "http://192.168.3.21:8765",
            ),
            merged.lanURLs,
        )
    }

    // ---- 交接 URL

    @Test fun buildHandoffUrlEncodesParams() {
        assertEquals(
            "http://192.168.1.8:8080/__agy/handoff?t=abc-_123&next=%2Fc%2Fcascade-42",
            NetworkRouter.buildHandoffUrl("http://192.168.1.8:8080", "abc-_123", "/c/cascade-42"),
        )
        assertEquals(
            "https://agy.example.com/__agy/handoff?t=a%2Bb%3D&next=%2Fc%2Fx%3Ftab%3D1%26q%3Da%20b",
            NetworkRouter.buildHandoffUrl("https://agy.example.com", "a+b=", "/c/x?tab=1&q=a b"),
        )
        // 内部路径不允许作为 next
        assertEquals(
            "https://agy.example.com/__agy/handoff?t=t&next=%2F",
            NetworkRouter.buildHandoffUrl("https://agy.example.com", "t", "/__agy/login"),
        )
    }

    @Test fun parseHandoffToken() {
        assertEquals("tok", NetworkRouter.parseHandoffToken("""{"token":"tok","next":"/c/1"}"""))
        assertNull(NetworkRouter.parseHandoffToken("""{"token":""}"""))
        assertNull(NetworkRouter.parseHandoffToken("<html>"))
    }

    // ---- 切换时保留 /c/<id>

    @Test fun resolveSwitchUrlKeepsConversationViaHandoff() = runBlocking {
        var askedOrigin: String? = null
        var askedPath: String? = null
        val url = NetworkRouter.resolveSwitchUrl(
            currentOrigin = "https://agy.example.com",
            targetOrigin = "http://192.168.1.8:8080",
            nextPath = "/c/abc123",
        ) { o, p -> askedOrigin = o; askedPath = p; "TOKEN" }
        assertEquals("https://agy.example.com", askedOrigin) // token 在当前（已登录）线路上换
        assertEquals("/c/abc123", askedPath)
        assertEquals("http://192.168.1.8:8080/__agy/handoff?t=TOKEN&next=%2Fc%2Fabc123", url)
    }

    @Test fun resolveSwitchUrlFallsBackToDirectWithPath() = runBlocking {
        val noToken = NetworkRouter.resolveSwitchUrl("https://agy.example.com", "http://192.168.1.8:8080", "/c/abc123") { _, _ -> null }
        assertEquals("http://192.168.1.8:8080/c/abc123", noToken)
        var called = false
        val noCurrent = NetworkRouter.resolveSwitchUrl(null, "http://192.168.1.8:8080", "/c/abc123") { _, _ -> called = true; "T" }
        assertEquals("http://192.168.1.8:8080/c/abc123", noCurrent)
        val same = NetworkRouter.resolveSwitchUrl("http://192.168.1.8:8080", "http://192.168.1.8:8080", "/c/x") { _, _ -> called = true; "T" }
        assertEquals("http://192.168.1.8:8080/c/x", same)
        assertFalse(called)
        val unsafe = NetworkRouter.resolveSwitchUrl(null, "http://192.168.1.8:8080", "//evil.com/x")
        assertEquals("http://192.168.1.8:8080/", unsafe)
    }

    @Test fun pathHelpers() {
        assertEquals("/c/abc?x=1", NetworkRouter.pathOf("https://agy.example.com/c/abc?x=1#frag"))
        assertEquals("/", NetworkRouter.pathOf("https://agy.example.com"))
        assertEquals("https://agy.example.com", NetworkRouter.originOf("https://agy.example.com:443/c/abc"))
        assertEquals("http://192.168.1.8:8080", NetworkRouter.originOf("http://192.168.1.8:8080/c/abc"))
        assertNull(NetworkRouter.originOf("about:blank"))
        assertNull(NetworkRouter.originOf("data:text/html,hi"))
        assertEquals("/c/abc", NetworkRouter.conversationPathOf("https://agy.example.com/c/abc/sub?x=1"))
        assertEquals("/c/abc", NetworkRouter.conversationPathOf("/c/abc#top"))
        assertEquals("abc", NetworkRouter.conversationIdOf("/c/abc/"))
        assertNull(NetworkRouter.conversationPathOf("https://agy.example.com/"))
        assertNull(NetworkRouter.conversationPathOf("https://agy.example.com/c/"))
        assertEquals("/", NetworkRouter.sanitizeNextPath("/__agy/handoff?t=x"))
        assertEquals("/", NetworkRouter.sanitizeNextPath("https://evil.com"))
        assertEquals("/c/1", NetworkRouter.sanitizeNextPath(" /c/1 "))
    }
}
