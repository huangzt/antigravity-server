package com.antigravity.mobile.offline

import com.antigravity.mobile.model.ServerConfig
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.withTimeoutOrNull
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.HttpCookie
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.URI
import java.net.URL
import java.security.SecureRandom
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import javax.net.ssl.SNIHostName
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory

/**
 * 本地回环代理网关（http://127.0.0.1:18765，端口冲突时自动回落随机端口）。
 * 对照 ios-app/Sources/Services/LocalGateway.swift（含热切防死锁、弱网连接重置、
 * 静态资源保护及 If-None-Match 剥离防 304 漏缓存）。
 *
 * - WebView 永远只加载本地 loopback origin，网络切换/杀掉重开实现 0ms 启动与零白屏热切。
 * - 除 /__agy/sidecar/{port}/~s/{cap}/... 外，其余所有本地请求必须携带 256 位 HttpOnly __agy_local_gate Cookie。
 * - 纯 JVM 实现（不依赖 android.*），可直接跑 JVM 集成测试。
 */
class LocalGateway(
    val bundleStore: OfflineBundleStore,
    private val preferredPort: Int = DEFAULT_PORT,
    private val sessionProvider: () -> String? = { SessionCookieStore.load() },
    private val sessionSaver: (String) -> Unit = { SessionCookieStore.save(it) },
    private val sessionDeleter: () -> Unit = { SessionCookieStore.delete() },
) {
    @Volatile var onAuthExpired: (() -> Unit)? = null
    @Volatile var onUpstreamFailed: ((String) -> Unit)? = null
    @Volatile var onSessionUpdated: ((String) -> Unit)? = null
    @Volatile var onFirstLiveHTMLServed: (() -> Unit)? = null

    val gateToken: String = ByteArray(32).let { bytes ->
        SecureRandom().nextBytes(bytes)
        bytes.joinToString("") { "%02x".format(it.toInt() and 0xFF) }
    }

    private val lock = Any()
    private val nextTaskId = AtomicInteger(1)
    private var serverSocket: ServerSocket? = null
    @Volatile private var boundPort: Int = 0
    @Volatile private var activeUpstreamOrigin: String? = null
    private var routeGeneration: Long = 0L
    private val upstreamWaiters = LinkedHashMap<UUID, CompletableDeferred<String?>>()
    private val routeChangeWaiters = LinkedHashMap<UUID, Pair<Long, CompletableDeferred<String?>>>()
    private val activeTasks = ConcurrentHashMap<Int, ActiveHttpTask>()
    private val activeWebSockets = ConcurrentHashMap<UUID, WebSocketTunnelPair>()
    private val lastUpstreamFailureAtMs = AtomicLong(0L)
    private val lastInboundWSActivityAtMs = AtomicLong(0L)
    private val lastFirstHTMLNotifyAtMs = AtomicLong(0L)

    private val executor = Executors.newCachedThreadPool { r ->
        Thread(r, "agy-local-gw").apply { isDaemon = true }
    }

    val port: Int get() = boundPort
    val baseOrigin: String get() = "http://127.0.0.1:$boundPort"
    val activeUpstream: String? get() = activeUpstreamOrigin
    val hasActiveWebSocket: Boolean get() = activeWebSockets.isNotEmpty()

    fun url(path: String): String {
        val p = if (path.startsWith("/")) path else "/$path"
        return "$baseOrigin$p"
    }

    // ---- 监听生命周期 ----

    fun ensureStarted(): Int {
        synchronized(lock) {
            val existing = serverSocket
            if (existing != null && !existing.isClosed && boundPort > 0) {
                return boundPort
            }
            val loopAddr = InetAddress.getByName("127.0.0.1")
            val ss = try {
                ServerSocket().apply {
                    reuseAddress = true
                    bind(InetSocketAddress(loopAddr, preferredPort), 64)
                }
            } catch (_: IOException) {
                ServerSocket().apply {
                    reuseAddress = true
                    bind(InetSocketAddress(loopAddr, 0), 64)
                }
            }
            serverSocket = ss
            boundPort = ss.localPort
            executor.execute { acceptLoop(ss) }
            return boundPort
        }
    }

    /** 真实回环 TCP 探测，防止系统长静默后监听 socket 假活。 */
    fun probeListenerAlive(timeoutMs: Long = 350L): Boolean {
        val currentPort = synchronized(lock) {
            val ss = serverSocket
            if (ss == null || ss.isClosed || boundPort <= 0) return false
            boundPort
        }
        return try {
            Socket().use { s ->
                s.connect(InetSocketAddress("127.0.0.1", currentPort), timeoutMs.toInt().coerceAtLeast(50))
                true
            }
        } catch (_: Throwable) {
            false
        }
    }

    private fun drainWebSockets(): List<WebSocketTunnelPair> {
        val out = ArrayList<WebSocketTunnelPair>()
        val iter = activeWebSockets.entries.iterator()
        while (iter.hasNext()) {
            val e = iter.next()
            if (activeWebSockets.remove(e.key, e.value)) {
                out.add(e.value)
            }
        }
        return out
    }

    /** 关闭旧监听与陈旧连接并重建回环监听，保留 activeUpstream 与 gateToken。 */
    fun restartListener(): Int {
        val wsToClose: List<WebSocketTunnelPair>
        val tasksToCancel: List<ActiveHttpTask>
        val oldSocket: ServerSocket?
        synchronized(lock) {
            oldSocket = serverSocket
            serverSocket = null
            wsToClose = drainWebSockets()
            tasksToCancel = ArrayList(activeTasks.values)
        }
        runCatching { oldSocket?.close() }
        wsToClose.forEach { it.close() }
        tasksToCancel.forEach { cancelHttpTask(it) }
        runCatching { Thread.sleep(80L) }
        return ensureStarted()
    }

    fun stop() {
        val waiters: List<CompletableDeferred<String?>>
        val routeWaiters: List<CompletableDeferred<String?>>
        val wsToClose: List<WebSocketTunnelPair>
        val tasksToCancel: List<ActiveHttpTask>
        val ss: ServerSocket?
        synchronized(lock) {
            ss = serverSocket
            serverSocket = null
            boundPort = 0
            activeUpstreamOrigin = null
            waiters = upstreamWaiters.values.toList()
            upstreamWaiters.clear()
            routeWaiters = routeChangeWaiters.values.map { it.second }
            routeChangeWaiters.clear()
            wsToClose = drainWebSockets()
            tasksToCancel = ArrayList(activeTasks.values)
        }
        runCatching { ss?.close() }
        waiters.forEach { it.complete(null) }
        routeWaiters.forEach { it.complete(null) }
        wsToClose.forEach { it.close() }
        tasksToCancel.forEach { cancelHttpTask(it) }
    }

    // ---- 路由管理 ----

    fun failAllWaiters() {
        val (waiters, routeWaiters) = synchronized(lock) {
            val w = upstreamWaiters.values.toList().also { upstreamWaiters.clear() }
            val rw = routeChangeWaiters.values.map { it.second }.also { routeChangeWaiters.clear() }
            w to rw
        }
        waiters.forEach { it.complete(null) }
        routeWaiters.forEach { it.complete(null) }
    }

    fun setUpstream(origin: String?) {
        val norm = origin?.trim()?.trimEnd('/')?.takeIf { it.isNotEmpty() }
        val (waiters, routeWaiters) = synchronized(lock) {
            activeUpstreamOrigin = norm
            if (norm != null) {
                routeGeneration += 1L
                val gen = routeGeneration
                val w: List<CompletableDeferred<String?>> = upstreamWaiters.values.toList().also { upstreamWaiters.clear() }
                val rw: MutableList<CompletableDeferred<String?>> = mutableListOf()
                val iter = routeChangeWaiters.entries.iterator()
                while (iter.hasNext()) {
                    val e = iter.next()
                    if (e.value.first < gen) {
                        rw.add(e.value.second)
                        iter.remove()
                    }
                }
                w to (rw as List<CompletableDeferred<String?>>)
            } else {
                emptyList<CompletableDeferred<String?>>() to emptyList<CompletableDeferred<String?>>()
            }
        }
        if (norm != null) {
            waiters.forEach { it.complete(norm) }
            routeWaiters.forEach { it.complete(norm) }
        }
    }

    /** 热切换上游地址：立即关闭旧 WS 隧道并取消指向旧 origin 的在途 HTTP 请求。 */
    fun switchUpstream(origin: String) {
        val norm = origin.trim().trimEnd('/')
        val waiters: List<CompletableDeferred<String?>>
        val routeWaiters: List<CompletableDeferred<String?>>
        val wsToClose: List<WebSocketTunnelPair>
        val tasksToCancel: List<ActiveHttpTask>
        synchronized(lock) {
            val changed = !activeUpstreamOrigin.equals(norm, ignoreCase = true)
            activeUpstreamOrigin = norm
            routeGeneration += 1L
            val gen = routeGeneration
            waiters = upstreamWaiters.values.toList()
            upstreamWaiters.clear()
            routeWaiters = mutableListOf<CompletableDeferred<String?>>().also { rw ->
                val iter = routeChangeWaiters.entries.iterator()
                while (iter.hasNext()) {
                    val e = iter.next()
                    if (e.value.first < gen) {
                        rw.add(e.value.second)
                        iter.remove()
                    }
                }
            }
            if (changed) {
                wsToClose = drainWebSockets()
                tasksToCancel = activeTasks.values.filter { !it.upstreamOrigin.equals(norm, ignoreCase = true) }
            } else {
                wsToClose = emptyList()
                tasksToCancel = emptyList()
            }
        }
        waiters.forEach { it.complete(norm) }
        routeWaiters.forEach { it.complete(norm) }
        wsToClose.forEach { it.close() }
        tasksToCancel.forEach { cancelHttpTask(it) }
    }

    /**
     * 切网测速前进入预备态：先清空 activeUpstreamOrigin、立即断开死 WebSocket 隧道并取消非静态请求，
     * 让 WebView 唤醒后的重连安静挂起在 waitForUpstream 内，避免往旧死连接发请求顶高前端退避。
     */
    fun prepareForRouteChange(includeStaticAssets: Boolean = false) {
        val wsToClose: List<WebSocketTunnelPair>
        synchronized(lock) {
            activeUpstreamOrigin = null
            routeGeneration += 1L
            wsToClose = drainWebSockets()
        }
        val tasksToCancel = activeTasks.values.filter { task ->
            includeStaticAssets || !task.isCacheableCandidate
        }
        wsToClose.forEach { it.close() }
        tasksToCancel.forEach { cancelHttpTask(it) }
    }

    /** 仅递增路由代际并唤醒同源重试等待者（例如公网域名 Wi-Fi -> 5G 切网确认）。 */
    fun notifyUpstreamRecovered() {
        val (origin, routeWaiters) = synchronized(lock) {
            val cur = activeUpstreamOrigin?.takeIf { it.isNotEmpty() } ?: return
            routeGeneration += 1L
            val gen = routeGeneration
            val rw = mutableListOf<CompletableDeferred<String?>>()
            val iter = routeChangeWaiters.entries.iterator()
            while (iter.hasNext()) {
                val e = iter.next()
                if (e.value.first < gen) {
                    rw.add(e.value.second)
                    iter.remove()
                }
            }
            cur to rw
        }
        routeWaiters.forEach { it.complete(origin) }
    }

    /** 判断从后台切回后当前连接是否可能已假死。 */
    fun needsReconnectAfterBackground(awayDurationMs: Long): Boolean {
        val now = System.currentTimeMillis()
        if (activeWebSockets.isEmpty()) return true
        if (awayDurationMs >= 15_000L) return true
        val lastWs = lastInboundWSActivityAtMs.get()
        if (lastWs == 0L || now - lastWs >= 15_000L) return true
        val lastFail = lastUpstreamFailureAtMs.get()
        if (lastFail > 0L && now - lastFail <= awayDurationMs + 5_000L) return true
        return false
    }

    /**
     * 清理僵死 WebSocket 隧道与超时非静态 HTTP 请求，不切换 upstream、不误杀新鲜 CSS/JS 下载。
     */
    fun resetConnectionsForReconnect(minTaskAgeMs: Long = 0L, includeStaticAssets: Boolean = false, forceCloseWebSockets: Boolean = true) {
        val now = System.currentTimeMillis()
        val (curOrigin, routeWaiters, wsToClose) = synchronized(lock) {
            val lastWs = lastInboundWSActivityAtMs.get()
            val shouldCloseWS = forceCloseWebSockets || lastWs == 0L || now - lastWs >= 5_000L
            val ws = if (shouldCloseWS) drainWebSockets() else emptyList()
            val rw = mutableListOf<CompletableDeferred<String?>>()
            val cur = activeUpstreamOrigin?.takeIf { it.isNotEmpty() }
            if (cur != null) {
                routeGeneration += 1L
                val gen = routeGeneration
                val iter = routeChangeWaiters.entries.iterator()
                while (iter.hasNext()) {
                    val e = iter.next()
                    if (e.value.first < gen) {
                        rw.add(e.value.second)
                        iter.remove()
                    }
                }
            }
            Triple(cur, rw, ws)
        }
        val tasksToCancel = activeTasks.values.filter { task ->
            if (!includeStaticAssets && task.isCacheableCandidate) return@filter false
            now - task.startedAtMs >= minTaskAgeMs
        }
        wsToClose.forEach { it.close() }
        tasksToCancel.forEach { cancelHttpTask(it) }
        if (curOrigin != null) {
            routeWaiters.forEach { it.complete(curOrigin) }
        }
    }

    suspend fun waitForUpstream(timeoutMs: Long = 5_000L): String? {
        activeUpstreamOrigin?.takeIf { it.isNotEmpty() }?.let { return it }
        val waiterId = UUID.randomUUID()
        val deferred = CompletableDeferred<String?>()
        val immediate = synchronized(lock) {
            val cur = activeUpstreamOrigin?.takeIf { it.isNotEmpty() }
            if (cur != null) {
                cur
            } else {
                upstreamWaiters[waiterId] = deferred
                null
            }
        }
        if (immediate != null) return immediate
        val result = withTimeoutOrNull(timeoutMs) { deferred.await() }
        if (result == null) {
            synchronized(lock) { upstreamWaiters.remove(waiterId) }
        }
        return result
    }

    suspend fun waitForRouteChangeOrRecovery(sinceGeneration: Long, timeoutMs: Long = 1_800L): String? {
        val waiterId = UUID.randomUUID()
        val deferred = CompletableDeferred<String?>()
        val immediate = synchronized(lock) {
            val cur = activeUpstreamOrigin?.takeIf { it.isNotEmpty() }
            if (cur != null && routeGeneration > sinceGeneration) {
                cur
            } else {
                routeChangeWaiters[waiterId] = sinceGeneration to deferred
                null
            }
        }
        if (immediate != null) return immediate
        val result = withTimeoutOrNull(timeoutMs) { deferred.await() }
        if (result == null) {
            synchronized(lock) { routeChangeWaiters.remove(waiterId) }
        }
        return result
    }

    private fun cancelHttpTask(task: ActiveHttpTask) {
        task.cancelledByRouteSwitch.set(true)
        runCatching { task.clientSocket.close() }
        val conn = task.connection
        if (conn != null) {
            executor.execute { runCatching { conn.disconnect() } }
        }
    }

    // ---- 连接受理 ----

    private fun acceptLoop(ss: ServerSocket) {
        while (!ss.isClosed) {
            val client = try {
                ss.accept()
            } catch (_: IOException) {
                break
            }
            runCatching { client.tcpNoDelay = true }
            executor.execute { handleClientConnection(client) }
        }
    }

    private fun handleClientConnection(client: Socket) {
        var handedOff = false
        try {
            val input = client.getInputStream()
            val output = client.getOutputStream()
            var leftover = ByteArray(0)

            while (!client.isClosed) {
                val reader = BufferedSocketReader(input, leftover)
                val headerResult = reader.readHeaders(MAX_HEADER_BYTES) ?: break
                val req = parseHTTPRequest(headerResult.headerBytes) ?: run {
                    sendSimpleResponse(output, 400, "Bad Request", "Bad Request", close = true)
                    break
                }

                if (!isAuthorizedLocalRequest(req)) {
                    sendSimpleResponse(output, 403, "Forbidden", "Forbidden", close = true)
                    break
                }

                if (req.isWebSocketUpgrade) {
                    handedOff = true
                    handleWebSocketUpgrade(req, client, output)
                    return
                }

                val body = try {
                    when {
                        req.isChunkedBody -> reader.readChunkedBody(MAX_BODY_BYTES)
                        req.contentLength > 0 -> reader.readExact(req.contentLength, MAX_BODY_BYTES)
                        else -> ByteArray(0)
                    }
                } catch (_: Exception) {
                    sendSimpleResponse(output, 400, "Bad Request", "Invalid body", close = true)
                    break
                }
                leftover = reader.drainRemaining()
                val closeAfter = req.wantsConnectionClose

                // 离线快路径（GET / HEAD）
                if (req.method == "GET" || req.method == "HEAD") {
                    if (isOfflineHTMLCandidate(req) &&
                        bundleStore.hasActiveBundle &&
                        !sessionProvider().isNullOrEmpty()
                    ) {
                        val html = bundleStore.cachedHTML()
                        if (html != null) {
                            val ok = sendBufferedResponse(
                                output = output,
                                status = 200,
                                reason = "OK",
                                contentType = "text/html; charset=utf-8",
                                cacheControl = "no-store",
                                body = if (req.method == "HEAD") null else html,
                                contentLength = html.size,
                                close = closeAfter,
                            )
                            if (!ok || closeAfter) break
                            continue
                        }
                    }

                    if (bundleStore.shouldCacheStaticAsset(req.pathOnly)) {
                        val cached = bundleStore.cachedAsset(req.target)
                        if (cached != null) {
                            val ok = sendBufferedResponse(
                                output = output,
                                status = cached.statusCode,
                                reason = "OK",
                                contentType = cached.contentType,
                                cacheControl = "private, max-age=300",
                                body = if (req.method == "HEAD") null else cached.body,
                                contentLength = cached.body.size,
                                close = closeAfter,
                            )
                            if (!ok || closeAfter) break
                            continue
                        }
                    }
                }

                val keepAlive = proxyHTTPRequest(req, body, client, output, closeAfter)
                if (!keepAlive || closeAfter) break
            }
        } catch (_: Throwable) {
            // 客户端断开或网络中断
        } finally {
            if (!handedOff) runCatching { client.close() }
        }
    }

    private fun isLikelyStreamingRequest(req: ParsedHTTPRequest): Boolean {
        val accept = req.header("Accept")?.lowercase().orEmpty()
        if (accept.contains("text/event-stream")) return true
        val ct = req.header("Content-Type")?.lowercase().orEmpty()
        if (ct.contains("application/connect+")) return true
        val path = req.pathOnly.lowercase()
        return path.contains("stream") ||
            path.contains("subscribe") ||
            path.contains("watch") ||
            path.contains("events")
    }

    private fun isAuthorizedLocalRequest(req: ParsedHTTPRequest): Boolean {
        if (req.isSidecarCapabilityRequest) return true
        val cookies = parseCookieHeader(req.headerValues("Cookie"))
        return cookies[LOCAL_GATE_COOKIE_NAME] == gateToken
    }

    // ---- HTTP 流式代理 ----

    private fun proxyHTTPRequest(
        req: ParsedHTTPRequest,
        body: ByteArray,
        clientSocket: Socket,
        clientOutput: OutputStream,
        closeAfter: Boolean,
    ): Boolean {
        val isCacheableCandidate = req.method == "GET" && bundleStore.shouldCacheStaticAsset(req.pathOnly)
        val waitTimeoutMs = if (isCacheableCandidate) 6_000L else 3_500L
        val upstreamOrigin = runCatching {
            kotlinx.coroutines.runBlocking { waitForUpstream(waitTimeoutMs) }
        }.getOrNull()
        if (upstreamOrigin.isNullOrEmpty()) {
            sendSimpleResponse(clientOutput, 503, "Service Unavailable", "Upstream not available", close = true)
            return false
        }
        if (!ServerConfig.isCleartextAllowed(upstreamOrigin)) {
            sendSimpleResponse(clientOutput, 502, "Bad Gateway", "Cleartext upstream disallowed", close = true)
            return false
        }

        val trackFirstLiveHTML = req.method == "GET" &&
            req.pathOnly == "/" &&
            req.header("Accept")?.contains("text/html") == true &&
            !bundleStore.hasActiveBundle

        val taskId = nextTaskId.getAndIncrement()
        val taskRecord = ActiveHttpTask(
            id = taskId,
            upstreamOrigin = upstreamOrigin,
            clientSocket = clientSocket,
            isCacheableCandidate = isCacheableCandidate,
            startedAtMs = System.currentTimeMillis(),
        )
        activeTasks[taskId] = taskRecord
        var headersSent = false

        try {
            val conn = (URL(upstreamOrigin + req.target).openConnection() as HttpURLConnection).apply {
                taskRecord.connection = this
                requestMethod = req.method
                connectTimeout = if (ServerConfig.isLANOrigin(upstreamOrigin)) 2_000 else 6_000
                readTimeout = if (isLikelyStreamingRequest(req)) 300_000 else 15_000
                useCaches = false
                instanceFollowRedirects = false
                for ((name, value) in req.headers) {
                    val lower = name.lowercase()
                    if (lower in STRIPPED_REQ_HEADERS || lower.startsWith("sec-fetch-")) continue
                    if (isCacheableCandidate && (lower == "if-none-match" || lower == "if-modified-since")) continue
                    addRequestProperty(name, value)
                }
                val rawOrigin = req.header("Origin")?.trim().orEmpty()
                if (rawOrigin.equals("null", ignoreCase = true)) {
                    // 保留沙盒 iframe 的 Origin: null，确保 agy-server 回显 Access-Control-Allow-Origin: null
                    setRequestProperty("Origin", "null")
                } else if (rawOrigin.isNotEmpty()) {
                    setRequestProperty("Origin", upstreamOrigin)
                }
                req.header("Referer")?.takeIf { it.isNotEmpty() }?.let { referer ->
                    val localPrefix = baseOrigin
                    val rewritten = if (referer.startsWith(localPrefix, ignoreCase = true)) {
                        upstreamOrigin + referer.substring(localPrefix.length)
                    } else {
                        "$upstreamOrigin/"
                    }
                    setRequestProperty("Referer", rewritten)
                }
                buildUpstreamCookieHeader(req.headerValues("Cookie"), req.isSidecarCapabilityRequest)?.let {
                    setRequestProperty("Cookie", it)
                }
                if (body.isNotEmpty()) {
                    doOutput = true
                    setFixedLengthStreamingMode(body.size)
                }
            }

            if (taskRecord.cancelledByRouteSwitch.get()) return false
            if (body.isNotEmpty()) {
                conn.outputStream.use { it.write(body) }
            }

            val code = conn.responseCode
            val contentType = conn.getHeaderField("Content-Type").orEmpty()
            val bodyAllowed = req.method != "HEAD" && code != 204 && code != 304 && code !in 100..199

            // 同步 agy_session Set-Cookie
            val setCookieValues = collectHeaderValues(conn.headerFields, "Set-Cookie")
            val forwardedCookies = mutableListOf<String>()
            for (rawCookie in setCookieValues) {
                val parsedList = runCatching { HttpCookie.parse(rawCookie) }.getOrNull().orEmpty()
                if (parsedList.isEmpty()) continue
                for (c in parsedList) {
                    if (c.name == "agy_session") {
                        val lowerRaw = rawCookie.lowercase()
                        val expired = c.value.isNullOrEmpty() || c.maxAge == 0L || lowerRaw.contains("max-age=0") || lowerRaw.contains("max-age=-")
                        if (expired) {
                            sessionDeleter()
                        } else {
                            sessionSaver(c.value)
                            onSessionUpdated?.invoke(c.value)
                        }
                    } else if (c.name != LOCAL_GATE_COOKIE_NAME) {
                        val path = c.path?.takeIf { it.isNotEmpty() } ?: "/"
                        forwardedCookies.add("Set-Cookie: ${c.name}=${c.value}; Path=$path\r\n")
                    }
                }
            }

            val isAuthExempt = req.pathOnly.startsWith("/__agy/login") ||
                req.pathOnly.startsWith("/__agy/handoff") ||
                req.pathOnly.startsWith("/__agy/api/login") ||
                req.pathOnly.startsWith("/__agy/api/powertools/ping") ||
                req.isSidecarCapabilityRequest
            if (!isAuthExempt) {
                val loc = conn.getHeaderField("Location").orEmpty()
                if (code == 401 || ((code == 302 || code == 303 || code == 307) && loc.contains("/__agy/login"))) {
                    sessionDeleter()
                    onAuthExpired?.invoke()
                }
            }

            val headerBuilder = StringBuilder()
            headerBuilder.append("HTTP/1.1 ").append(code).append(' ').append(reasonPhrase(code)).append("\r\n")
            for ((rawKey, values) in conn.headerFields) {
                val key = rawKey ?: continue
                val lower = key.lowercase()
                if (lower in STRIPPED_RESP_HEADERS) continue
                for (v in values) {
                    if (lower == "location") {
                        headerBuilder.append("Location: ").append(rewriteLocation(v, upstreamOrigin)).append("\r\n")
                    } else if (lower == "access-control-allow-origin") {
                        headerBuilder.append("Access-Control-Allow-Origin: ").append(rewriteCORSOrigin(v, upstreamOrigin, baseOrigin)).append("\r\n")
                    } else if (lower == "content-security-policy") {
                        headerBuilder.append("Content-Security-Policy: ").append(rewriteCSPOrigins(v, upstreamOrigin, baseOrigin)).append("\r\n")
                    } else {
                        headerBuilder.append(key).append(": ").append(v).append("\r\n")
                    }
                }
            }
            forwardedCookies.forEach { headerBuilder.append(it) }
            if (bodyAllowed) {
                headerBuilder.append("Transfer-Encoding: chunked\r\n")
            } else if (req.method == "HEAD") {
                conn.getHeaderField("Content-Length")?.let { headerBuilder.append("Content-Length: ").append(it).append("\r\n") }
            }
            headerBuilder.append("Connection: ").append(if (closeAfter) "close" else "keep-alive").append("\r\n\r\n")

            if (taskRecord.cancelledByRouteSwitch.get()) return false
            synchronized(clientOutput) {
                clientOutput.write(headerBuilder.toString().toByteArray(Charsets.UTF_8))
                clientOutput.flush()
            }
            headersSent = true

            var writeThroughBuf: ByteArrayOutputStream? =
                if (isCacheableCandidate && code == 200 && !contentType.lowercase().contains("text/html")) {
                    ByteArrayOutputStream()
                } else {
                    null
                }
            val liveHtmlBuf: ByteArrayOutputStream? =
                if (trackFirstLiveHTML && code == 200 && contentType.lowercase().contains("text/html")) {
                    ByteArrayOutputStream()
                } else {
                    null
                }

            if (bodyAllowed) {
                val stream = if (code >= 400) conn.errorStream else conn.inputStream
                if (stream != null) {
                    val buf = ByteArray(16 * 1024)
                    stream.use { s ->
                        while (true) {
                            val n = s.read(buf)
                            if (n < 0) break
                            if (n == 0) continue
                            if (taskRecord.cancelledByRouteSwitch.get()) return false
                            synchronized(clientOutput) {
                                clientOutput.write("${n.toString(16)}\r\n".toByteArray(Charsets.US_ASCII))
                                clientOutput.write(buf, 0, n)
                                clientOutput.write(CRLF)
                                clientOutput.flush()
                            }
                            if (writeThroughBuf != null) {
                                if (writeThroughBuf.size() + n <= OfflineBundleStore.MAX_WRITE_THROUGH_BYTES) {
                                    writeThroughBuf.write(buf, 0, n)
                                } else {
                                    writeThroughBuf = null
                                }
                            }
                            if (liveHtmlBuf != null && liveHtmlBuf.size() < 512 * 1024) {
                                val room = 512 * 1024 - liveHtmlBuf.size()
                                liveHtmlBuf.write(buf, 0, minOf(n, room))
                            }
                        }
                    }
                }
                if (taskRecord.cancelledByRouteSwitch.get()) return false
                synchronized(clientOutput) {
                    clientOutput.write(CHUNK_END)
                    clientOutput.flush()
                }
            }

            if (writeThroughBuf != null && writeThroughBuf.size() > 0) {
                bundleStore.storeWriteThroughAsset(req.target, writeThroughBuf.toByteArray(), contentType)
            }
            if (liveHtmlBuf != null && liveHtmlBuf.size() > 0) {
                val probeStr = String(liveHtmlBuf.toByteArray(), Charsets.UTF_8)
                if (probeStr.contains("__APP_CONFIG__")) {
                    emitFirstLiveHTMLServed()
                }
            }
            return true
        } catch (_: Throwable) {
            if (!taskRecord.cancelledByRouteSwitch.get()) {
                emitUpstreamFailure(upstreamOrigin)
                if (!headersSent && !clientSocket.isClosed) {
                    sendSimpleResponse(clientOutput, 502, "Bad Gateway", "Upstream request failed", close = true)
                }
            }
            return false
        } finally {
            activeTasks.remove(taskId)
            runCatching { taskRecord.connection?.disconnect() }
        }
    }

    // ---- WebSocket 原始字节双向透传 ----

    private fun handleWebSocketUpgrade(req: ParsedHTTPRequest, clientSocket: Socket, clientOutput: OutputStream) {
        // 控制初始等待/建连/握手在 main.js 的 4s dialTimeoutMs 内，并支持一次透明的切线/同源恢复重试。
        var lastAttemptGeneration = 0L
        var attempt = 0
        while (attempt < 2) {
            val upstreamOrigin = runCatching {
                kotlinx.coroutines.runBlocking {
                    if (attempt == 0) waitForUpstream(3_200L)
                    else waitForRouteChangeOrRecovery(lastAttemptGeneration, 1_800L)
                }
            }.getOrNull()
            attempt += 1

            if (upstreamOrigin.isNullOrEmpty()) {
                sendSimpleResponse(clientOutput, 503, "Service Unavailable", "Upstream unavailable", close = true)
                runCatching { clientSocket.close() }
                return
            }
            lastAttemptGeneration = synchronized(lock) { routeGeneration }
            if (!ServerConfig.isCleartextAllowed(upstreamOrigin)) {
                sendSimpleResponse(clientOutput, 502, "Bad Gateway", "Cleartext upstream disallowed", close = true)
                runCatching { clientSocket.close() }
                return
            }
            val uri = try { URI(upstreamOrigin) } catch (_: Exception) {
                sendSimpleResponse(clientOutput, 502, "Bad Gateway", "Invalid upstream", close = true)
                runCatching { clientSocket.close() }
                return
            }
            val scheme = uri.scheme?.lowercase().orEmpty()
            val host = uri.host.orEmpty()
            if (host.isEmpty()) {
                sendSimpleResponse(clientOutput, 502, "Bad Gateway", "Invalid upstream", close = true)
                runCatching { clientSocket.close() }
                return
            }
            val isTLS = scheme == "https"
            val port = if (uri.port != -1) uri.port else if (isTLS) 443 else 80
            val isLAN = ServerConfig.isLANOrigin(upstreamOrigin)
            val dialTimeoutMs = if (isLAN) 800 else 2_200
            val hsTimeoutMs = if (isLAN) 1_200 else 2_200

            val upstreamSocket = try {
                val raw = Socket()
                raw.tcpNoDelay = true
                runCatching { raw.keepAlive = true }
                raw.connect(InetSocketAddress(host, port), dialTimeoutMs)
                raw.soTimeout = hsTimeoutMs
                if (isTLS) {
                    val sslFactory = SSLSocketFactory.getDefault() as SSLSocketFactory
                    (sslFactory.createSocket(raw, host, port, true) as SSLSocket).apply {
                        val params = sslParameters
                        params.serverNames = listOf(SNIHostName(host))
                        // 强制 ALPN http/1.1，避免 HTTP/2 导致 Upgrade: websocket 失效
                        params.applicationProtocols = arrayOf("http/1.1")
                        sslParameters = params
                        startHandshake()
                    }
                } else {
                    raw
                }
            } catch (_: Throwable) {
                emitUpstreamFailure(upstreamOrigin)
                if (attempt < 2) {
                    continue
                }
                sendSimpleResponse(clientOutput, 502, "Bad Gateway", "WebSocket upstream unreachable", close = true)
                runCatching { clientSocket.close() }
                return
            }

            val curAfterDial = activeUpstreamOrigin
            if (curAfterDial != null && !curAfterDial.equals(upstreamOrigin, ignoreCase = true)) {
                runCatching { upstreamSocket.close() }
                if (attempt < 2) {
                    continue
                }
                runCatching { clientSocket.close() }
                return
            }

            val hostHeader = if ((isTLS && port == 443) || (!isTLS && port == 80)) host else "$host:$port"
            val hs = StringBuilder()
            hs.append("GET ").append(req.target).append(" HTTP/1.1\r\n")
            val reqOrigin = req.header("Origin")?.trim().orEmpty()
            val wsOrigin = if (req.isSidecarCapabilityRequest && reqOrigin.equals("null", ignoreCase = true)) "null" else upstreamOrigin
            hs.append("Host: ").append(hostHeader).append("\r\n")
            hs.append("Origin: ").append(wsOrigin).append("\r\n")
            hs.append("Referer: ").append(upstreamOrigin).append("/\r\n")
            hs.append("Connection: Upgrade\r\n")
            hs.append("Upgrade: websocket\r\n")
            val skipWs = setOf("host", "origin", "referer", "connection", "upgrade", "cookie")
            for ((name, value) in req.headers) {
                val lower = name.lowercase()
                if (lower in skipWs || lower.startsWith("sec-fetch-")) continue
                hs.append(name).append(": ").append(value).append("\r\n")
            }
            buildUpstreamCookieHeader(req.headerValues("Cookie"), req.isSidecarCapabilityRequest)?.let {
                hs.append("Cookie: ").append(it).append("\r\n")
            }
            hs.append("\r\n")

            val upIn: InputStream
            val upOut: OutputStream
            val headerResult = try {
                upOut = upstreamSocket.getOutputStream()
                upOut.write(hs.toString().toByteArray(Charsets.UTF_8))
                upOut.flush()
                upIn = upstreamSocket.getInputStream()
                BufferedSocketReader(upIn, ByteArray(0)).readHeaders(MAX_HEADER_BYTES)
            } catch (_: Throwable) {
                runCatching { upstreamSocket.close() }
                emitUpstreamFailure(upstreamOrigin)
                if (attempt < 2) {
                    continue
                }
                runCatching { clientSocket.close() }
                return
            }

            if (headerResult == null) {
                runCatching { upstreamSocket.close() }
                emitUpstreamFailure(upstreamOrigin)
                if (attempt < 2) {
                    continue
                }
                sendSimpleResponse(clientOutput, 502, "Bad Gateway", "WebSocket handshake failed", close = true)
                runCatching { clientSocket.close() }
                return
            }

            val curAfterHs = activeUpstreamOrigin
            if (curAfterHs != null && !curAfterHs.equals(upstreamOrigin, ignoreCase = true)) {
                runCatching { upstreamSocket.close() }
                if (attempt < 2) {
                    continue
                }
                runCatching { clientSocket.close() }
                return
            }

            val statusLine = String(headerResult.headerBytes, Charsets.ISO_8859_1).substringBefore("\r\n")
            if (statusLine.contains(" 401 ") && !req.isSidecarCapabilityRequest) {
                sessionDeleter()
                onAuthExpired?.invoke()
            }
            val isServerError = statusLine.contains(" 500 ") ||
                statusLine.contains(" 502 ") ||
                statusLine.contains(" 503 ") ||
                statusLine.contains(" 504 ")
            if (isServerError) {
                emitUpstreamFailure(upstreamOrigin)
                if (attempt < 2) {
                    runCatching { upstreamSocket.close() }
                    continue
                }
            }

            try {
                synchronized(clientOutput) {
                    clientOutput.write(headerResult.headerBytes)
                    clientOutput.write(HEADER_END)
                    if (headerResult.leftover.isNotEmpty()) {
                        clientOutput.write(headerResult.leftover)
                    }
                    clientOutput.flush()
                }
            } catch (_: Throwable) {
                runCatching { upstreamSocket.close() }
                runCatching { clientSocket.close() }
                return
            }

            if (!statusLine.contains(" 101 ")) {
                runCatching { upstreamSocket.close() }
                runCatching { clientSocket.close() }
                return
            }

            runCatching { upstreamSocket.soTimeout = 0 }
            runCatching { clientSocket.soTimeout = 0 }

            val tunnelId = UUID.randomUUID()
            val pair = WebSocketTunnelPair(clientSocket, upstreamSocket)
            activeWebSockets[tunnelId] = pair
            lastInboundWSActivityAtMs.set(System.currentTimeMillis())

            val cleanup = {
                activeWebSockets.remove(tunnelId)?.close() ?: pair.close()
            }

            executor.execute { pumpRaw(clientSocket.getInputStream(), upOut, isInbound = false, cleanup) }
            executor.execute { pumpRaw(upIn, clientOutput, isInbound = true, cleanup) }
            return
        }
    }

    private fun pumpRaw(src: InputStream, dst: OutputStream, isInbound: Boolean, onDone: () -> Unit) {
        val buf = ByteArray(64 * 1024)
        try {
            while (true) {
                val n = src.read(buf)
                if (n < 0) break
                if (n == 0) continue
                if (isInbound) lastInboundWSActivityAtMs.set(System.currentTimeMillis())
                synchronized(dst) {
                    dst.write(buf, 0, n)
                    dst.flush()
                }
            }
        } catch (_: Throwable) {
            // 连接关闭或重置
        } finally {
            onDone()
        }
    }

    // ---- 限频回调 ----

    private fun emitUpstreamFailure(origin: String) {
        val now = System.currentTimeMillis()
        val prev = lastUpstreamFailureAtMs.get()
        if (now - prev >= 800L && lastUpstreamFailureAtMs.compareAndSet(prev, now)) {
            onUpstreamFailed?.invoke(origin)
        }
    }

    private fun emitFirstLiveHTMLServed() {
        val now = System.currentTimeMillis()
        val prev = lastFirstHTMLNotifyAtMs.get()
        if (now - prev >= 10_000L && lastFirstHTMLNotifyAtMs.compareAndSet(prev, now)) {
            onFirstLiveHTMLServed?.invoke()
        }
    }

    // ---- HTTP 编解码辅助 ----

    private fun buildUpstreamCookieHeader(values: List<String>, isSidecar: Boolean): String? {
        val pairs = parseCookiePairs(values).filter { it.first != LOCAL_GATE_COOKIE_NAME }.toMutableList()
        if (!isSidecar) {
            pairs.removeAll { it.first == "agy_session" }
            sessionProvider()?.takeIf { it.isNotEmpty() }?.let { pairs.add("agy_session" to it) }
        }
        if (pairs.isEmpty()) return null
        return pairs.joinToString("; ") { "${it.first}=${it.second}" }
    }

    private fun rewriteLocation(location: String, upstreamOrigin: String): String {
        val cleanUp = upstreamOrigin.trimEnd('/')
        return if (location.startsWith(cleanUp, ignoreCase = true)) {
            baseOrigin + location.substring(cleanUp.length)
        } else {
            location
        }
    }

    private fun rewriteCORSOrigin(value: String, upstreamOrigin: String, localOrigin: String): String {
        return if (value.trim().equals(upstreamOrigin.trimEnd('/'), ignoreCase = true)) localOrigin else value
    }

    private fun rewriteCSPOrigins(value: String, upstreamOrigin: String, localOrigin: String): String {
        val cleanUp = upstreamOrigin.trimEnd('/')
        val cleanLocal = localOrigin.trimEnd('/')
        var out = value.replace(cleanUp, cleanLocal, ignoreCase = true)
        val upWS = when {
            cleanUp.startsWith("https://", ignoreCase = true) -> "wss://" + cleanUp.substring("https://".length)
            cleanUp.startsWith("http://", ignoreCase = true) -> "ws://" + cleanUp.substring("http://".length)
            else -> null
        }
        if (upWS != null) {
            val localWS = if (cleanLocal.startsWith("https://", ignoreCase = true)) {
                "wss://" + cleanLocal.substring("https://".length)
            } else {
                "ws://" + cleanLocal.substring("http://".length)
            }
            out = out.replace(upWS, localWS, ignoreCase = true)
        }
        return out
    }

    private fun collectHeaderValues(headers: Map<String?, List<String>>, name: String): List<String> {
        val out = mutableListOf<String>()
        for ((k, list) in headers) {
            if (k != null && k.equals(name, ignoreCase = true)) out.addAll(list)
        }
        return out
    }

    private fun sendSimpleResponse(output: OutputStream, status: Int, reason: String, body: String, close: Boolean) {
        val data = body.toByteArray(Charsets.UTF_8)
        sendBufferedResponse(output, status, reason, "text/plain; charset=utf-8", "no-store", data, data.size, close)
    }

    private fun sendBufferedResponse(
        output: OutputStream,
        status: Int,
        reason: String,
        contentType: String,
        cacheControl: String,
        body: ByteArray?,
        contentLength: Int,
        close: Boolean,
    ): Boolean {
        val header = "HTTP/1.1 $status $reason\r\n" +
            "Content-Type: $contentType\r\n" +
            "Cache-Control: $cacheControl\r\n" +
            "Content-Length: $contentLength\r\n" +
            "Connection: ${if (close) "close" else "keep-alive"}\r\n\r\n"
        return try {
            synchronized(output) {
                output.write(header.toByteArray(Charsets.US_ASCII))
                if (body != null && body.isNotEmpty()) output.write(body)
                output.flush()
            }
            true
        } catch (_: Throwable) {
            false
        }
    }

    private data class ActiveHttpTask(
        val id: Int,
        val upstreamOrigin: String,
        val clientSocket: Socket,
        val isCacheableCandidate: Boolean,
        val startedAtMs: Long,
        val cancelledByRouteSwitch: AtomicBoolean = AtomicBoolean(false),
        @Volatile var connection: HttpURLConnection? = null,
    )

    private class WebSocketTunnelPair(private val client: Socket, private val upstream: Socket) {
        private val closed = AtomicBoolean(false)
        fun close() {
            if (closed.compareAndSet(false, true)) {
                runCatching { client.close() }
                runCatching { upstream.close() }
            }
        }
    }

    private data class ParsedHTTPRequest(
        val method: String,
        val target: String,
        val pathOnly: String,
        val version: String,
        val headers: List<Pair<String, String>>,
    ) {
        fun header(name: String): String? = headers.firstOrNull { it.first.equals(name, ignoreCase = true) }?.second
        fun headerValues(name: String): List<String> = headers.filter { it.first.equals(name, ignoreCase = true) }.map { it.second }
        val isWebSocketUpgrade: Boolean get() = header("Upgrade")?.equals("websocket", ignoreCase = true) == true
        val isChunkedBody: Boolean get() = header("Transfer-Encoding")?.lowercase()?.contains("chunked") == true
        val contentLength: Int get() = header("Content-Length")?.trim()?.toIntOrNull()?.coerceAtLeast(0) ?: 0
        val wantsConnectionClose: Boolean
            get() {
                val conn = header("Connection")?.lowercase()
                if (conn != null) return conn.contains("close")
                return version.equals("HTTP/1.0", ignoreCase = true)
            }
        val isSidecarCapabilityRequest: Boolean get() = SIDECAR_CAP_REGEX.containsMatchIn(pathOnly)
    }

    private data class HeaderReadResult(val headerBytes: ByteArray, val leftover: ByteArray)

    private class BufferedSocketReader(private val input: InputStream, initialBuffer: ByteArray) {
        private var buf = initialBuffer
        private var eof = false

        fun readHeaders(maxBytes: Int): HeaderReadResult? {
            while (true) {
                val idx = indexOf(buf, HEADER_END)
                if (idx >= 0) {
                    val headerBytes = buf.copyOfRange(0, idx)
                    val leftover = buf.copyOfRange(idx + HEADER_END.size, buf.size)
                    buf = leftover
                    return HeaderReadResult(headerBytes, leftover)
                }
                if (buf.size > maxBytes || eof) return null
                if (!fill()) return null
            }
        }

        fun readExact(count: Int, maxBytes: Int): ByteArray {
            if (count > maxBytes) throw IOException("body too large")
            val out = ByteArrayOutputStream(count)
            while (out.size() < count) {
                if (buf.isNotEmpty()) {
                    val take = minOf(buf.size, count - out.size())
                    out.write(buf, 0, take)
                    buf = buf.copyOfRange(take, buf.size)
                } else {
                    if (eof || !fill()) throw IOException("unexpected EOF")
                }
            }
            return out.toByteArray()
        }

        fun readChunkedBody(maxBytes: Int): ByteArray {
            val out = ByteArrayOutputStream()
            while (true) {
                val lineBytes = readUntilCrlf(1024)
                val hexToken = String(lineBytes, Charsets.US_ASCII).substringBefore(';').trim()
                val size = hexToken.toIntOrNull(16) ?: throw IOException("invalid chunk size")
                if (size < 0) throw IOException("negative chunk size")
                if (size == 0) {
                    while (readUntilCrlf(8192).isNotEmpty()) {
                        // consume trailers
                    }
                    return out.toByteArray()
                }
                if (out.size() + size > maxBytes) throw IOException("chunked body too large")
                out.write(readExact(size, maxBytes))
                val tail = readExact(2, 4)
                if (!tail.contentEquals(CRLF)) throw IOException("missing chunk CRLF")
            }
        }

        fun drainRemaining(): ByteArray = buf.also { buf = ByteArray(0) }

        private fun readUntilCrlf(maxBytes: Int): ByteArray {
            while (true) {
                val idx = indexOf(buf, CRLF)
                if (idx >= 0) {
                    val line = buf.copyOfRange(0, idx)
                    buf = buf.copyOfRange(idx + CRLF.size, buf.size)
                    return line
                }
                if (buf.size > maxBytes || eof || !fill()) throw IOException("unexpected EOF reading line")
            }
        }

        private fun fill(): Boolean {
            val tmp = ByteArray(8 * 1024)
            val n = input.read(tmp)
            if (n < 0) {
                eof = true
                return false
            }
            if (n == 0) return true
            val next = ByteArray(buf.size + n)
            System.arraycopy(buf, 0, next, 0, buf.size)
            System.arraycopy(tmp, 0, next, buf.size, n)
            buf = next
            return true
        }
    }

    companion object {
        const val DEFAULT_PORT = 18765
        const val LOCAL_GATE_COOKIE_NAME = "__agy_local_gate"
        private const val MAX_HEADER_BYTES = 64 * 1024
        private const val MAX_BODY_BYTES = 100 * 1024 * 1024
        private val CRLF = byteArrayOf('\r'.code.toByte(), '\n'.code.toByte())
        private val HEADER_END = byteArrayOf('\r'.code.toByte(), '\n'.code.toByte(), '\r'.code.toByte(), '\n'.code.toByte())
        private val CHUNK_END = "0\r\n\r\n".toByteArray(Charsets.US_ASCII)
        private val SIDECAR_CAP_REGEX = Regex("""^/__agy/sidecar/[^/]+/~s/[0-9a-fA-F]{32,}(/|$)""")

        private val STRIPPED_REQ_HEADERS = setOf(
            "host", "connection", "keep-alive", "proxy-connection",
            "te", "trailer", "transfer-encoding", "upgrade",
            "content-length", "accept-encoding", "cookie",
            "origin", "referer",
        )
        private val STRIPPED_RESP_HEADERS = setOf(
            "transfer-encoding", "content-length", "content-encoding",
            "connection", "keep-alive", "set-cookie",
        )

        private fun parseHTTPRequest(headerBytes: ByteArray): ParsedHTTPRequest? {
            val text = String(headerBytes, Charsets.ISO_8859_1)
            val lines = text.split("\r\n")
            if (lines.isEmpty()) return null
            val parts = lines[0].split(" ")
            if (parts.size < 3) return null
            val method = parts[0].trim().uppercase()
            val target = parts[1].trim()
            val version = parts[2].trim()
            if (method.isEmpty() || !target.startsWith("/")) return null
            val pathOnly = target.substringBefore('?')
            val headers = mutableListOf<Pair<String, String>>()
            for (i in 1 until lines.size) {
                val line = lines[i]
                val colon = line.indexOf(':')
                if (colon <= 0) continue
                headers.add(line.substring(0, colon).trim() to line.substring(colon + 1).trim())
            }
            return ParsedHTTPRequest(method, target, pathOnly, version, headers)
        }

        private fun parseCookiePairs(values: List<String>): List<Pair<String, String>> {
            val out = mutableListOf<Pair<String, String>>()
            for (header in values) {
                for (part in header.split(';')) {
                    val eq = part.indexOf('=')
                    if (eq <= 0) continue
                    val name = part.substring(0, eq).trim()
                    val value = part.substring(eq + 1).trim()
                    if (name.isNotEmpty()) out.add(name to value)
                }
            }
            return out
        }

        private fun parseCookieHeader(values: List<String>): Map<String, String> =
            parseCookiePairs(values).associate { it.first to it.second }

        private fun isOfflineHTMLCandidate(req: ParsedHTTPRequest): Boolean {
            val path = req.pathOnly
            if (path.startsWith("/__agy/") || path.startsWith("/api/") || path.startsWith("/exa.") || hasStaticExtension(path)) {
                return false
            }
            val dest = req.header("Sec-Fetch-Dest")?.lowercase()
            if (dest != null && dest != "document") return false
            val mode = req.header("Sec-Fetch-Mode")?.lowercase()
            if (mode != null && mode != "navigate") return false
            val accept = req.header("Accept").orEmpty().lowercase()
            return accept.contains("text/html")
        }

        private fun hasStaticExtension(path: String): Boolean {
            val dot = path.lastIndexOf('.')
            return dot > path.lastIndexOf('/') && dot < path.length - 1
        }

        private fun indexOf(haystack: ByteArray, needle: ByteArray): Int {
            outer@ for (i in 0..haystack.size - needle.size) {
                for (j in needle.indices) {
                    if (haystack[i + j] != needle[j]) continue@outer
                }
                return i
            }
            return -1
        }

        private fun reasonPhrase(code: Int): String = when (code) {
            101 -> "Switching Protocols"
            200 -> "OK"
            201 -> "Created"
            204 -> "No Content"
            206 -> "Partial Content"
            301 -> "Moved Permanently"
            302 -> "Found"
            303 -> "See Other"
            304 -> "Not Modified"
            307 -> "Temporary Redirect"
            308 -> "Permanent Redirect"
            400 -> "Bad Request"
            401 -> "Unauthorized"
            403 -> "Forbidden"
            404 -> "Not Found"
            405 -> "Method Not Allowed"
            409 -> "Conflict"
            429 -> "Too Many Requests"
            500 -> "Internal Server Error"
            502 -> "Bad Gateway"
            503 -> "Service Unavailable"
            504 -> "Gateway Timeout"
            else -> "OK"
        }
    }
}
