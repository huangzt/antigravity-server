package com.antigravity.mobile.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerConfigTest {

    @Test fun normalizeOriginAddsSchemeByHostKind() {
        assertEquals("http://192.168.1.8:8080", ServerConfig.normalizeOrigin("192.168.1.8:8080"))
        assertEquals("http://10.0.0.2", ServerConfig.normalizeOrigin(" 10.0.0.2 "))
        assertEquals("http://mac.local:8080", ServerConfig.normalizeOrigin("mac.local:8080"))
        assertEquals("http://localhost:3000", ServerConfig.normalizeOrigin("localhost:3000"))
        assertEquals("https://agy.example.com", ServerConfig.normalizeOrigin("agy.example.com"))
    }

    @Test fun normalizeOriginStripsPathQueryAndDefaultPorts() {
        assertEquals("https://agy.example.com", ServerConfig.normalizeOrigin("https://agy.example.com:443/c/abc?x=1"))
        assertEquals("http://192.168.1.8", ServerConfig.normalizeOrigin("http://192.168.1.8:80/"))
        assertEquals("https://192.168.1.8:80", ServerConfig.normalizeOrigin("https://192.168.1.8:80"))
        assertEquals("http://agy.example.com:8443", ServerConfig.normalizeOrigin("HTTP://agy.example.com:8443/__agy/login?t=x"))
    }

    @Test fun normalizeOriginRejectsInvalid() {
        assertNull(ServerConfig.normalizeOrigin(""))
        assertNull(ServerConfig.normalizeOrigin("   "))
        assertNull(ServerConfig.normalizeOrigin("ftp://192.168.1.8"))
        assertNull(ServerConfig.normalizeOrigin("antigravity://c/abc"))
        assertNull(ServerConfig.normalizeOrigin("https://"))
    }

    @Test fun isLANOrigin() {
        assertTrue(ServerConfig.isLANOrigin("http://192.168.1.8:8080"))
        assertTrue(ServerConfig.isLANOrigin("http://10.1.2.3"))
        assertTrue(ServerConfig.isLANOrigin("http://172.16.0.1"))
        assertTrue(ServerConfig.isLANOrigin("http://100.64.0.3:8080"))
        assertTrue(ServerConfig.isLANOrigin("http://localhost:3000"))
        assertTrue(ServerConfig.isLANOrigin("http://127.0.0.1"))
        assertTrue(ServerConfig.isLANOrigin("https://studio.local"))
        assertFalse(ServerConfig.isLANOrigin("https://agy.example.com"))
        assertFalse(ServerConfig.isLANOrigin("not a url"))
    }

    @Test fun allOriginsLanFirstDeduped() {
        val cfg = ServerConfig(
            publicURL = "https://agy.example.com",
            lanURLs = listOf("http://192.168.1.8:8080", "192.168.1.8:8080", "https://agy.example.com"),
        )
        assertEquals(
            listOf(
                RouteOrigin("http://192.168.1.8:8080", RouteKind.LAN),
                RouteOrigin("https://agy.example.com", RouteKind.LAN),
            ),
            cfg.allOrigins,
        )
    }

    @Test fun routeKindUsesConfigThenHeuristic() {
        val cfg = ServerConfig(publicURL = "https://agy.example.com", lanURLs = listOf("https://mac.tail.ts.net"))
        assertEquals(RouteKind.LAN, cfg.routeKind("https://mac.tail.ts.net/c/1"))
        assertEquals(RouteKind.PUBLIC_DOMAIN, cfg.routeKind("https://agy.example.com"))
        assertEquals(RouteKind.LAN, cfg.routeKind("http://192.168.9.9"))
        assertEquals(RouteKind.PUBLIC_DOMAIN, cfg.routeKind("https://other.example.com"))
    }

    @Test fun jsonRoundTripKeepsConversationPath() {
        val cfg = ServerConfig(
            publicURL = "https://agy.example.com",
            lanURLs = listOf("http://192.168.1.8:8080"),
            preferLAN = false,
            pushEnabled = false,
            liveActivityEnabled = true,
            lastActiveOrigin = "http://192.168.1.8:8080",
            lastConversationPath = "/c/abc",
        )
        assertEquals(cfg, ServerConfig.fromJson(cfg.toJson()))
        // 非 /c/ 开头的路径不恢复
        assertNull(ServerConfig.fromJson("""{"lastConversationPath":"/settings"}""")?.lastConversationPath)
        // iOS 写的旧数据（没有新字段）也能读
        val legacy = ServerConfig.fromJson("""{"publicURL":"https://agy.example.com"}""")!!
        assertTrue(legacy.preferLAN)
        assertTrue(legacy.pushEnabled)
        assertNull(legacy.lastActiveOrigin)
    }
}
