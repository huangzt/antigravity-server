package com.antigravity.mobile.offline

import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.model.ServerConfig
import com.antigravity.mobile.router.NetworkRouter
import com.antigravity.mobile.web.WebPolicy
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.URL
import java.nio.file.Files
import java.security.MessageDigest
import java.util.Base64
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlin.concurrent.thread

/**
 * 端到端 JVM 集成测试：完整对齐 iOS 14 项 Swift 6 冒烟测试 + cellularOnly 跳过局域网探测 + 断链 CSS 自愈脚本。
 */
class OfflineGatewayIntegrationTest {

    private class MockServer(val label: String) {
        val version = AtomicReference("ver_1")
        val csrf = AtomicReference("csrf-A1")
        val mainJsHits = AtomicInteger(0)
        private val pool = Executors.newCachedThreadPool { r -> Thread(r, "mock-$label").apply { isDaemon = true } }
        private val serverSocket = ServerSocket(0, 32, InetAddress.getByName("127.0.0.1"))
        val port: Int get() = serverSocket.localPort
        val origin: String get() = "http://127.0.0.1:$port"

        init {
            pool.execute {
                while (!serverSocket.isClosed) {
                    val s = try { serverSocket.accept() } catch (_: Exception) { break }
                    pool.execute { handle(s) }
                }
            }
        }

        fun close() {
            runCatching { serverSocket.close() }
            pool.shutdownNow()
        }

        private fun handle(socket: Socket) {
            socket.use { s ->
                val input = s.getInputStream()
                val out = s.getOutputStream()
                val headerText = readHeadersText(input) ?: return
                val lines = headerText.split("\r\n")
                val reqParts = lines[0].split(" ")
                if (reqParts.size < 2) return
                val method = reqParts[0]
                val target = reqParts[1]
                val path = target.substringBefore('?')
                val headers = mutableMapOf<String, String>()
                for (i in 1 until lines.size) {
                    val idx = lines[i].indexOf(':')
                    if (idx > 0) headers[lines[i].substring(0, idx).trim().lowercase()] = lines[i].substring(idx + 1).trim()
                }

                if (headers["upgrade"]?.equals("websocket", ignoreCase = true) == true) {
                    val key = headers["sec-websocket-key"].orEmpty()
                    val accept = Base64.getEncoder().encodeToString(
                        MessageDigest.getInstance("SHA-1")
                            .digest((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").toByteArray(Charsets.UTF_8)),
                    )
                    val wsOrigin = headers["origin"].orEmpty()
                    val wsCookie = headers["cookie"].orEmpty()
                    out.write(
                        ("HTTP/1.1 101 Switching Protocols\r\n" +
                            "Upgrade: websocket\r\n" +
                            "Connection: Upgrade\r\n" +
                            "Sec-WebSocket-Accept: $accept\r\n\r\n").toByteArray(Charsets.US_ASCII),
                    )
                    out.flush()
                    while (!s.isClosed) {
                        val b0 = input.read()
                        if (b0 < 0) break
                        val b1 = input.read()
                        if (b1 < 0) break
                        val opcode = b0 and 0x0F
                        if (opcode == 0x08) break
                        val masked = (b1 and 0x80) != 0
                        var len = b1 and 0x7F
                        if (len == 126) len = (input.read() shl 8) or input.read()
                        val mask = if (masked) ByteArray(4).also { readExact(input, it) } else null
                        val payload = ByteArray(len).also { readExact(input, it) }
                        if (mask != null) for (i in payload.indices) payload[i] = (payload[i].toInt() xor mask[i % 4].toInt()).toByte()
                        val reply = "$label:${String(payload, Charsets.UTF_8)}|origin=$wsOrigin|cookie=$wsCookie".toByteArray(Charsets.UTF_8)
                        if (reply.size < 126) {
                            out.write(byteArrayOf(0x81.toByte(), reply.size.toByte()))
                        } else {
                            out.write(byteArrayOf(0x81.toByte(), 126.toByte(), ((reply.size ushr 8) and 0xFF).toByte(), (reply.size and 0xFF).toByte()))
                        }
                        out.write(reply)
                        out.flush()
                    }
                    return
                }

                val contentLen = headers["content-length"]?.toIntOrNull() ?: 0
                val bodyBytes = if (contentLen > 0) ByteArray(contentLen).also { readExact(input, it) } else ByteArray(0)
                val bodyStr = String(bodyBytes, Charsets.UTF_8)

                fun send(status: Int, ct: String, data: ByteArray) {
                    val hdr = "HTTP/1.1 $status OK\r\nContent-Type: $ct\r\nContent-Length: ${data.size}\r\nConnection: close\r\n\r\n"
                    out.write(hdr.toByteArray(Charsets.US_ASCII))
                    out.write(data)
                    out.flush()
                }

                when {
                    path == "/__agy/api/mobile/manifest" -> {
                        val ver = version.get()
                        val obj = JSONObject()
                            .put("schemaVersion", 1)
                            .put("bundleVersion", ver)
                            .put("cacheKey", "ck1")
                            .put("mainJsPath", "/main.js?agy=ck1")
                            .put("mainJsEtag", "\"etag-$ver\"")
                            .put("htmlHash", "h-$ver")
                            .put("csrfToken", csrf.get())
                            .put("preloadPaths", JSONArray(listOf("/", "/main.js?agy=ck1")))
                        send(200, "application/json", obj.toString().toByteArray(Charsets.UTF_8))
                    }
                    path == "/" -> {
                        val html = "<!doctype html><html><head>" +
                            "<link rel=\"preconnect\" href=\"https://fonts.googleapis.com\" />" +
                            "<link rel=\"stylesheet\" href=\"/styles/jetbox.css?v=1\" />" +
                            "<link href='/styles/tailwind.css?v=2' rel='stylesheet' />" +
                            "<link rel=\"stylesheet\" href=\"https://cdn.example.com/ext.css\" />" +
                            "<script>window.__APP_CONFIG__={\"csrfToken\":\"${csrf.get()}\"};</script>" +
                            "</head><body>VER:${version.get()}</body></html>"
                        send(200, "text/html; charset=utf-8", html.toByteArray(Charsets.UTF_8))
                    }
                    path == "/main.js" -> {
                        mainJsHits.incrementAndGet()
                        val js = "// VER:${version.get()}\n" + "var x=1;\n".repeat(64)
                        send(200, "application/javascript", js.toByteArray(Charsets.UTF_8))
                    }
                    path == "/styles/jetbox.css" -> send(200, "text/css; charset=utf-8", "/* jetbox */ .jb{color:blue}".toByteArray(Charsets.UTF_8))
                    path == "/styles/tailwind.css" -> {
                        if (headers.containsKey("if-none-match")) {
                            out.write("HTTP/1.1 304 Not Modified\r\nConnection: close\r\n\r\n".toByteArray(Charsets.US_ASCII))
                            out.flush()
                        } else {
                            send(200, "text/css; charset=utf-8", "/* tailwind */ body{display:flex}".toByteArray(Charsets.UTF_8))
                        }
                    }
                    path == "/assets/app.css" -> send(200, "text/css", "body{color:red}".toByteArray(Charsets.UTF_8))
                    path == "/assets/slow.css" -> {
                        Thread.sleep(350)
                        send(200, "text/css; charset=utf-8", "/* slow */ .ok{opacity:1}".toByteArray(Charsets.UTF_8))
                    }
                    path.startsWith("/__agy/sidecar/") -> send(200, "text/html", "<div>sidecar-ok</div>".toByteArray(Charsets.UTF_8))
                    path == "/api/hang" -> {
                        if (label == "A") {
                            try { Thread.sleep(10_000) } catch (_: InterruptedException) {}
                        } else {
                            send(200, "text/plain", "B:recovered".toByteArray(Charsets.UTF_8))
                        }
                    }
                    path == "/api/echo" -> {
                        val json = JSONObject()
                            .put("label", label)
                            .put("method", method)
                            .put("origin", headers["origin"].orEmpty())
                            .put("cookie", headers["cookie"].orEmpty())
                            .put("body", bodyStr)
                            .toString()
                        send(200, "application/json", json.toByteArray(Charsets.UTF_8))
                    }
                    else -> send(404, "text/plain", "not found".toByteArray(Charsets.UTF_8))
                }
            }
        }

        private fun readHeadersText(input: InputStream): String? {
            val buf = ByteArrayOutputStream()
            var state = 0
            while (buf.size() < 65536) {
                val b = input.read()
                if (b < 0) return null
                buf.write(b)
                state = when {
                    state == 0 && b == '\r'.code -> 1
                    state == 1 && b == '\n'.code -> 2
                    state == 2 && b == '\r'.code -> 3
                    state == 3 && b == '\n'.code -> return String(buf.toByteArray(), Charsets.ISO_8859_1).dropLast(4)
                    b == '\r'.code -> 1
                    else -> 0
                }
            }
            return null
        }

        private fun readExact(input: InputStream, dst: ByteArray) {
            var off = 0
            while (off < dst.size) {
                val n = input.read(dst, off, dst.size - off)
                if (n < 0) throw IllegalStateException("unexpected EOF")
                off += n
            }
        }
    }

    private fun httpReq(
        port: Int,
        method: String = "GET",
        path: String,
        headers: Map<String, String> = emptyMap(),
        body: ByteArray? = null,
        timeoutMs: Int = 5_000,
    ): Pair<Int, String> {
        val conn = (URL("http://127.0.0.1:$port$path").openConnection() as HttpURLConnection).apply {
            requestMethod = method
            connectTimeout = timeoutMs
            readTimeout = timeoutMs
            useCaches = false
            instanceFollowRedirects = false
            headers.forEach { (k, v) -> setRequestProperty(k, v) }
            if (body != null) {
                doOutput = true
                setFixedLengthStreamingMode(body.size)
            }
        }
        try {
            if (body != null) conn.outputStream.use { it.write(body) }
            val code = conn.responseCode
            val s = if (code >= 400) conn.errorStream else conn.inputStream
            val text = s?.use { it.readBytes().toString(Charsets.UTF_8) }.orEmpty()
            return code to text
        } finally {
            conn.disconnect()
        }
    }

    private fun rawTcp(port: Int, payload: String): String {
        Socket("127.0.0.1", port).use { s ->
            s.soTimeout = 5_000
            val out = s.getOutputStream()
            out.write(payload.toByteArray(Charsets.UTF_8))
            out.flush()
            return s.getInputStream().readBytes().toString(Charsets.UTF_8)
        }
    }

    private fun wsExchange(port: Int, gateToken: String, msg: String): Pair<Socket, String> {
        val s = Socket("127.0.0.1", port)
        s.soTimeout = 5_000
        val out = s.getOutputStream()
        val key = Base64.getEncoder().encodeToString("0123456789abcdef".toByteArray())
        val hs = "GET /connect-websocket HTTP/1.1\r\n" +
            "Host: 127.0.0.1:$port\r\n" +
            "Upgrade: websocket\r\n" +
            "Connection: Upgrade\r\n" +
            "Sec-WebSocket-Key: $key\r\n" +
            "Sec-WebSocket-Version: 13\r\n" +
            "Cookie: ${LocalGateway.LOCAL_GATE_COOKIE_NAME}=$gateToken\r\n" +
            "Origin: http://127.0.0.1:$port\r\n\r\n"
        out.write(hs.toByteArray(Charsets.US_ASCII))
        out.flush()
        val input = s.getInputStream()
        val hdr = ByteArrayOutputStream()
        var st = 0
        while (true) {
            val b = input.read()
            if (b < 0) throw IllegalStateException("WS handshake EOF")
            hdr.write(b)
            st = when {
                st == 0 && b == '\r'.code -> 1
                st == 1 && b == '\n'.code -> 2
                st == 2 && b == '\r'.code -> 3
                st == 3 && b == '\n'.code -> break
                b == '\r'.code -> 1
                else -> 0
            }
        }
        assertTrue("expected 101", String(hdr.toByteArray(), Charsets.US_ASCII).contains(" 101 "))
        val data = msg.toByteArray(Charsets.UTF_8)
        val mask = byteArrayOf(1, 2, 3, 4)
        out.write(byteArrayOf(0x81.toByte(), (0x80 or data.size).toByte()))
        out.write(mask)
        for (i in data.indices) out.write(data[i].toInt() xor mask[i % 4].toInt())
        out.flush()

        val r0 = input.read()
        val r1 = input.read()
        assertTrue("WS frame header missing", r0 >= 0 && r1 >= 0)
        var rLen = r1 and 0x7F
        if (rLen == 126) rLen = (input.read() shl 8) or input.read()
        val reply = ByteArray(rLen)
        var off = 0
        while (off < rLen) {
            val n = input.read(reply, off, rLen - off)
            if (n < 0) throw IllegalStateException("WS reply EOF")
            off += n
        }
        return s to String(reply, Charsets.UTF_8)
    }

    @Test
    fun fullOfflineGatewayAndWeakNetworkSmokeSuite() = runBlocking {
        val srvA = MockServer("A")
        val srvB = MockServer("B")
        val tmpDir = Files.createTempDirectory("agy_android_smoke_").toFile()
        var sessionMem = "smoke-session-123"
        val store = OfflineBundleStore(tmpDir)
        val gateway = LocalGateway(
            bundleStore = store,
            preferredPort = 0,
            sessionProvider = { sessionMem.ifEmpty { null } },
            sessionSaver = { sessionMem = it },
            sessionDeleter = { sessionMem = "" },
        )
        try {
            val localPort = gateway.ensureStarted()
            assertTrue(localPort > 0)
            gateway.setUpstream(srvA.origin)
            val gateHeader = mapOf("Cookie" to "${LocalGateway.LOCAL_GATE_COOKIE_NAME}=${gateway.gateToken}")

            // 1. Missing gate cookie -> 403
            val (s403, _) = httpReq(localPort, path = "/api/echo")
            assertEquals(403, s403)

            // 2. Sidecar /~s/ bypasses gate cookie
            val (sSidecar, sidecarBody) = httpReq(localPort, path = "/__agy/sidecar/3000/~s/0123456789abcdef0123456789abcdef/index.html")
            assertEquals(200, sSidecar)
            assertTrue(sidecarBody.contains("sidecar-ok"))

            // 3. Single-packet POST body, session cookie injection, Origin rewrite, Connection: close
            val postBody = """{"hello":"world","n":42}"""
            val rawPost = "POST /api/echo HTTP/1.1\r\n" +
                "Host: 127.0.0.1:$localPort\r\n" +
                "Cookie: ${LocalGateway.LOCAL_GATE_COOKIE_NAME}=${gateway.gateToken}\r\n" +
                "Origin: http://127.0.0.1:$localPort\r\n" +
                "Content-Type: application/json\r\n" +
                "Content-Length: ${postBody.toByteArray().size}\r\n" +
                "Connection: close\r\n\r\n$postBody"
            val postResp = rawTcp(localPort, rawPost)
            assertTrue("expected 200 OK in: $postResp", postResp.contains("200 OK"))
            assertTrue("expected Connection: close in: $postResp", postResp.contains("Connection: close"))
            assertTrue("expected session cookie in: $postResp", postResp.contains("smoke-session-123"))
            // JVM 的 JDK HttpURLConnection 默认剥离 Origin 受限请求头；Android 上则会原样发送重写后的 upstreamOrigin
            assertTrue("loopback origin must never leak: $postResp", !postResp.contains("127.0.0.1:$localPort"))
            assertTrue("expected rewritten or stripped origin in: $postResp", postResp.contains(srvA.origin) || postResp.contains(srvA.origin.replace("/", "\\/")) || postResp.contains("\"origin\":\"\""))
            assertTrue("expected post body in: $postResp", postResp.contains("""\"hello\":\"world\",\"n\":42"""))

            // 4. Write-through static CSS caching
            val (c1, css1) = httpReq(localPort, path = "/assets/app.css", headers = gateHeader)
            assertEquals(200, c1)
            assertTrue(css1.contains("color:red"))
            delay(250)

            // 5. Initial bundle sync installs A-slot + preloads HTML stylesheets
            val sync1 = store.syncIfNeeded(srvA.origin, "smoke-session-123")
            assertEquals(BundleSyncResult.InstalledFirstTime("ver_1"), sync1)
            assertTrue(store.hasActiveBundle)

            // Re-fetch /assets/app.css once active slot exists so write-through persists it to disk
            val (c2, _) = httpReq(localPort, path = "/assets/app.css", headers = gateHeader)
            assertEquals(200, c2)
            delay(250)

            // 6. Serve HTML, main.js, write-through CSS, and preloaded CSS offline with upstream stopped
            gateway.setUpstream("http://127.0.0.1:1")
            val (oh, offHtml) = httpReq(localPort, path = "/", headers = gateHeader + ("Accept" to "text/html"))
            assertEquals(200, oh)
            assertTrue(offHtml.contains("csrf-A1"))
            val (oj, offJs) = httpReq(localPort, path = "/main.js?agy=ck1", headers = gateHeader)
            assertEquals(200, oj)
            assertTrue(offJs.length > 256)
            val (oc, offCss) = httpReq(localPort, path = "/assets/app.css", headers = gateHeader)
            assertEquals(200, oc)
            assertTrue(offCss.contains("color:red"))
            val (ojb, offJb) = httpReq(localPort, path = "/styles/jetbox.css?v=1", headers = gateHeader)
            assertEquals(200, ojb)
            assertTrue(offJb.contains("jetbox"))
            val (otw, offTw) = httpReq(localPort, path = "/styles/tailwind.css?v=2", headers = gateHeader)
            assertEquals(200, otw)
            assertTrue(offTw.contains("display:flex"))

            // 7. WebSocket hot-swap A -> B without changing local port
            gateway.setUpstream(srvA.origin)
            val (wsA, msgA) = wsExchange(localPort, gateway.gateToken, "helloA")
            assertTrue(msgA.startsWith("A:helloA|") && msgA.contains("cookie=agy_session=smoke-session-123") && msgA.contains("origin=${srvA.origin}"))
            gateway.switchUpstream(srvB.origin)
            assertEquals(-1, runCatching { wsA.getInputStream().read() }.getOrDefault(-1))
            wsA.close()
            val (wsB, msgB) = wsExchange(localPort, gateway.gateToken, "helloB")
            assertTrue(msgB.startsWith("B:helloB|") && msgB.contains("origin=${srvB.origin}"))
            wsB.close()

            // 8. CSRF-only rotation patches HTML in-place with 0 main.js re-download
            gateway.switchUpstream(srvA.origin)
            val hitsBefore = srvA.mainJsHits.get()
            srvA.csrf.set("csrf-A2-rotated")
            val syncCsrf = store.syncIfNeeded(srvA.origin, "smoke-session-123")
            assertEquals(BundleSyncResult.CsrfUpdated, syncCsrf)
            assertEquals(hitsBefore, srvA.mainJsHits.get())
            val patchedHtml = String(store.cachedHTML()!!, Charsets.UTF_8)
            assertTrue(patchedHtml.contains("csrf-A2-rotated") && !patchedHtml.contains("csrf-A1"))

            // 9. Version bump downloads B-slot, preserves A-slot until activatePendingVersion()
            srvA.version.set("ver_2")
            val sync2 = store.syncIfNeeded(srvA.origin, "smoke-session-123")
            assertEquals(BundleSyncResult.UpdateReady("ver_2"), sync2)
            assertEquals("ver_1", store.activeVersion)
            assertEquals("ver_2", store.pendingVersion)
            assertTrue(String(store.cachedHTML()!!, Charsets.UTF_8).contains("VER:ver_1"))
            assertTrue(store.activatePendingVersion())
            assertEquals("ver_2", store.activeVersion)
            assertNull(store.pendingVersion)
            assertTrue(String(store.cachedHTML()!!, Charsets.UTF_8).contains("VER:ver_2"))

            // 10. Hanging POST on A aborts immediately on switchUpstream(B)
            gateway.switchUpstream(srvA.origin)
            val startSwitch = System.currentTimeMillis()
            val hangPost = async(Dispatchers.IO) {
                runCatching { httpReq(localPort, method = "POST", path = "/api/hang", headers = gateHeader, body = "{}".toByteArray()) }
            }
            delay(150)
            gateway.switchUpstream(srvB.origin)
            val hangResult = hangPost.await()
            val switchElapsed = System.currentTimeMillis() - startSwitch
            assertTrue("hanging POST should abort quickly: $hangResult (${switchElapsed}ms)", hangResult.isFailure && switchElapsed < 2_000)
            val (afterCode, afterBody) = httpReq(localPort, path = "/api/echo", headers = gateHeader)
            assertEquals(200, afterCode)
            assertTrue("expected B in: $afterBody", afterBody.contains("\"label\":\"B\""))

            // 11. Cold-start activeUpstream == null waiter wakes cleanly onto B
            gateway.setUpstream(null)
            val delayed = async(Dispatchers.IO) { httpReq(localPort, path = "/api/echo", headers = gateHeader) }
            delay(150)
            gateway.setUpstream(srvB.origin)
            val (dc, db) = delayed.await()
            assertEquals(200, dc)
            assertTrue(db.contains("\"label\":\"B\""))

            // 12. /main.js deduplicated across differing query strings offline
            gateway.setUpstream("http://127.0.0.1:1")
            val (dedupCode, dedupBody) = httpReq(localPort, path = "/main.js?v=99440909&agy=ck1", headers = gateHeader)
            assertEquals(200, dedupCode)
            assertTrue(dedupBody.contains("VER:ver_2"))

            // 13. Weak-network resetConnectionsForReconnect drops stale WS & POST while keeping originA
            gateway.switchUpstream(srvA.origin)
            val (wsR1, msgR1) = wsExchange(localPort, gateway.gateToken, "pingA")
            assertTrue(msgR1.startsWith("A:pingA|"))
            assertFalse(gateway.needsReconnectAfterBackground(2_000L))
            assertTrue(gateway.needsReconnectAfterBackground(25_000L))

            val startReset = System.currentTimeMillis()
            val resetPost = async(Dispatchers.IO) {
                runCatching { httpReq(localPort, method = "POST", path = "/api/hang", headers = gateHeader, body = "{}".toByteArray()) }
            }
            delay(150)
            gateway.resetConnectionsForReconnect(minTaskAgeMs = 0L, includeStaticAssets = false)
            assertEquals(-1, runCatching { wsR1.getInputStream().read() }.getOrDefault(-1))
            wsR1.close()
            assertTrue(resetPost.await().isFailure && System.currentTimeMillis() - startReset < 2_000L)
            assertEquals(srvA.origin, gateway.activeUpstream)
            assertTrue(gateway.needsReconnectAfterBackground(1_000L))
            val (rc, rb) = httpReq(localPort, path = "/api/echo", headers = gateHeader)
            assertEquals(200, rc)
            assertTrue(rb.contains("\"label\":\"A\""))
            val (wsR2, msgR2) = wsExchange(localPort, gateway.gateToken, "afterReset")
            assertTrue(msgR2.startsWith("A:afterReset|"))
            wsR2.close()

            // 14. Active-slot CSS backfill, If-None-Match stripping, and static asset survival during reconnect reset
            val twKey = OfflineBundleStore.sha256Hex("/styles/tailwind.css?v=2")
            val twBody = File(tmpDir, "slots/ver_2/files/$twKey.body")
            assertTrue(twBody.delete())
            assertNull(store.cachedAsset("/styles/tailwind.css?v=2"))
            val backfillSync = store.syncIfNeeded(srvA.origin, "smoke-session-123")
            assertEquals(BundleSyncResult.UpToDate, backfillSync)
            assertNotNull(store.cachedAsset("/styles/tailwind.css?v=2"))

            val (no304Code, no304Body) = httpReq(localPort, path = "/styles/tailwind.css?v=3", headers = gateHeader + ("If-None-Match" to "\"stale\""))
            assertEquals(200, no304Code)
            assertTrue(no304Body.contains("display:flex"))

            val slowCss = async(Dispatchers.IO) { httpReq(localPort, path = "/assets/slow.css", headers = gateHeader) }
            delay(100)
            gateway.resetConnectionsForReconnect(minTaskAgeMs = 0L, includeStaticAssets = false)
            val (slowCode, slowBody) = slowCss.await()
            assertEquals(200, slowCode)
            assertTrue(slowBody.contains(".ok{opacity:1}"))

            // 15. Transparent in-call WebSocket failover retry (dead origin -> onUpstreamFailed -> switchUpstream(B))
            gateway.setUpstream("http://127.0.0.1:1")
            gateway.onUpstreamFailed = { failedOrigin ->
                if (failedOrigin == "http://127.0.0.1:1") {
                    thread(isDaemon = true) {
                        Thread.sleep(80)
                        gateway.switchUpstream(srvB.origin)
                    }
                }
            }
            val (wsF, msgF) = wsExchange(localPort, gateway.gateToken, "failover")
            assertTrue("expected B:failover in: $msgF", msgF.startsWith("B:failover|"))
            gateway.onUpstreamFailed = null
            wsF.close()
            // 15b. Same-origin recovery retry (e.g. Wi-Fi -> 5G on the same public domain) via notifyUpstreamRecovered()
            // Wait past emitUpstreamFailure's 800ms rate limit from step 15.
            delay(900)
            gateway.setUpstream("http://127.0.0.1:1")
            var recoveredOnce = false
            gateway.onUpstreamFailed = { failedOrigin ->
                if (!recoveredOnce && failedOrigin == "http://127.0.0.1:1") {
                    recoveredOnce = true
                    thread(isDaemon = true) {
                        Thread.sleep(60)
                        gateway.notifyUpstreamRecovered()
                    }
                }
            }
            // Waiter must wake immediately on notifyUpstreamRecovered() instead of hanging for full 1.8s timeout.
            val startSameOrigin = System.currentTimeMillis()
            val (wsBadCode, _) = runCatching {
                val (s, m) = wsExchange(localPort, gateway.gateToken, "sameOrigin")
                s.close()
                200 to m
            }.getOrElse { 502 to "" }
            val elapsedSameOrigin = System.currentTimeMillis() - startSameOrigin
            assertTrue("expected onUpstreamFailed to trigger in step 15b", recoveredOnce)
            assertTrue("expected retry wake on notifyUpstreamRecovered() (<1000ms), got ${elapsedSameOrigin}ms", elapsedSameOrigin < 1_000L)
            assertEquals(502, wsBadCode)
            gateway.onUpstreamFailed = null
            // 15c. prepareForRouteChange() drops dead WS/POST and parks new WS/HTTP requests cleanly until setUpstream(B)
            gateway.switchUpstream(srvA.origin)
            val (wsPrepOld, msgPrepOld) = wsExchange(localPort, gateway.gateToken, "beforePrep")
            assertTrue(msgPrepOld.startsWith("A:beforePrep|"))
            val prepHangPost = async(Dispatchers.IO) {
                runCatching { httpReq(localPort, method = "POST", path = "/api/hang", headers = gateHeader, body = "{}".toByteArray()) }
            }
            delay(120)
            gateway.prepareForRouteChange()
            assertNull(gateway.activeUpstream)
            assertEquals(-1, runCatching { wsPrepOld.getInputStream().read() }.getOrDefault(-1))
            wsPrepOld.close()
            assertTrue(prepHangPost.await().isFailure)
            val parkedHttp = async(Dispatchers.IO) { httpReq(localPort, path = "/api/echo", headers = gateHeader) }
            val parkedWs = async(Dispatchers.IO) { wsExchange(localPort, gateway.gateToken, "afterPrep") }
            delay(150)
            gateway.setUpstream(srvB.origin)
            val (parkedCode, parkedBody) = parkedHttp.await()
            assertEquals(200, parkedCode)
            assertTrue(parkedBody.contains("\"label\":\"B\""))
            val (wsPrepNew, msgPrepNew) = parkedWs.await()
            assertTrue("expected B:afterPrep in: $msgPrepNew", msgPrepNew.startsWith("B:afterPrep|"))
            wsPrepNew.close()
            // 16. Loopback listener liveness probe & restartListener preserves upstream and serves HTTP + WS
            val aliveBefore = gateway.probeListenerAlive(350L)
            assertTrue("listener should be alive before restart", aliveBefore)
            gateway.switchUpstream(srvB.origin)
            val restartedPort = gateway.restartListener()
            assertTrue("restarted port must be > 0", restartedPort > 0)
            assertTrue("listener should be alive after restart", gateway.probeListenerAlive(350L))
            val (postRestartCode, postRestartBody) = httpReq(restartedPort, path = "/api/echo", headers = gateHeader)
            assertEquals(200, postRestartCode)
            assertTrue("expected B after restart in: $postRestartBody", postRestartBody.contains("\"label\":\"B\""))
            val (wsRestart, msgRestart) = wsExchange(restartedPort, gateway.gateToken, "afterRestart")
            assertTrue("expected B:afterRestart in: $msgRestart", msgRestart.startsWith("B:afterRestart|"))
            wsRestart.close()
        } finally {
            gateway.stop()
            assertFalse("listener should not be alive after stop", gateway.probeListenerAlive(200L))
            srvA.close()
            srvB.close()
            tmpDir.deleteRecursively()
        }
    }

    @Test
    fun extractStylesheetPathsFiltersCorrectly() {
        val html = """
            <link rel="preconnect" href="https://fonts.googleapis.com" />
            <link rel="stylesheet" href="/jetbox.css?v=4374f81b" />
            <link href='/compiled_tailwind.css?v=54483aac' rel='stylesheet'>
            <link rel="stylesheet" href="//cdn.example.com/a.css" />
            <link rel="stylesheet" href="https://cdn.example.com/b.css" />
            <link rel="icon" type="image/svg+xml" href="data:image/svg+xml,foo" />
        """.trimIndent()
        assertEquals(
            listOf("/jetbox.css?v=4374f81b", "/compiled_tailwind.css?v=54483aac"),
            OfflineBundleStore.extractStylesheetPaths(html),
        )
    }

    @Test
    fun cellularOnlySkipsPrivateLANProbing() = runBlocking {
        val cfg = ServerConfig(
            publicURL = "https://agy.example.com",
            lanURLs = listOf("http://192.168.1.8:8080", "http://10.0.0.2:8080", "http://172.16.0.5:8080", "http://100.64.1.2:8080"),
            preferLAN = true,
        )
        val probed = mutableMapOf<String, Long>()
        val sel = NetworkRouter.findBestRoute(
            config = cfg,
            probeFn = { origin, kind, timeout ->
                synchronized(probed) { probed[origin] = timeout }
                com.antigravity.mobile.model.RouteProbeResult(origin, kind, origin.startsWith("https://"), 42)
            },
            cellularOnly = true,
        )
        assertEquals("https://agy.example.com", sel.selected?.origin)
        assertFalse(probed.containsKey("http://192.168.1.8:8080"))
        assertFalse(probed.containsKey("http://10.0.0.2:8080"))
        assertFalse(probed.containsKey("http://172.16.0.5:8080"))
        assertEquals(NetworkRouter.LAN_CELLULAR_TIMEOUT_MS, probed["http://100.64.1.2:8080"])
        assertEquals(RouteKind.PUBLIC_DOMAIN, sel.selected?.kind)
    }

    @Test
    fun networkRecoveredScriptIncludesStylesheetRetryAndBlankReload() {
        val js = WebPolicy.buildNetworkRecoveredScript()
        assertTrue(js.contains("new Event('online')"))
        assertTrue(js.contains("new Event('focus')"))
        assertTrue(js.contains("link[rel~=\"stylesheet\"]"))
        assertTrue(js.contains("cloneNode(false)"))
        assertTrue(js.contains("root.children.length === 0"))
        assertTrue(js.contains("window.__agyRecoverTimers"))
        assertTrue(js.contains("recoverIfLostBanner"))
    }
}
