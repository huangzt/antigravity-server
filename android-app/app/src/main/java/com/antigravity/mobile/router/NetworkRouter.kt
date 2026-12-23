package com.antigravity.mobile.router

import android.webkit.CookieManager
import com.antigravity.mobile.model.AgyEndpoints
import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.model.RouteOrigin
import com.antigravity.mobile.model.RouteProbeResult
import com.antigravity.mobile.model.ServerConfig
import com.antigravity.mobile.offline.SessionCookieStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.net.URLEncoder

/** 单次测速函数，findBestRoute 里可注入（单测用假实现）。 */
typealias ProbeFn = suspend (origin: String, kind: RouteKind, timeoutMs: Long) -> RouteProbeResult

/** 换取交接 token 的函数，resolveSwitchUrl 里可注入（单测用假实现）。 */
typealias HandoffTokenFn = suspend (currentOrigin: String, nextPath: String) -> String?

/**
 * 选线 / 同步局域网地址 / 一次性 token 交接。对照 ios-app/Sources/Services/NetworkRouter.swift，
 * 以及 WebViewContainer.swift 里的 handoff()、fetchDiscoveredRoutes()。
 *
 * 与 iOS 的差异：iOS 在 WKWebView 里跑 fetch 以带上会话 cookie；Android 直接用
 * android.webkit.CookieManager 拿到 WebView 的 cookie，在原生侧用 HttpURLConnection 发请求，
 * 所以这里的方法都不依赖 WebView 实例。原生请求不带 Origin / Referer / Sec-Fetch-Site，
 * 服务端 auth.CheckSameOrigin 对这种请求放行（与 FCM 注册接口的约定一致）。
 *
 * 纯逻辑（排序、选线、合并、URL 拼接、路径处理）都拆成不碰 Android API 的函数，便于 JVM 单测。
 */
object NetworkRouter {
    /** 对照 iOS 超时：HTTP 局域网 0.6s，HTTPS 局域网 0.9s，纯蜂窝非私有局域网 0.45s，公网 2.5s。 */
    const val LAN_HTTP_TIMEOUT_MS = 600L
    const val LAN_HTTPS_TIMEOUT_MS = 900L
    const val LAN_CELLULAR_TIMEOUT_MS = 450L
    const val PUBLIC_TIMEOUT_MS = 2500L
    /** 对照 iOS timeoutIntervalForResource = timeout + 0.35s：单次探测的总时长上限。 */
    const val PROBE_RESOURCE_SLACK_MS = 350L
    /** /network 与 /handoff 这类带会话的 API 请求超时。 */
    const val API_TIMEOUT_MS = 5000L

    /** findBestRoute 的结果：selected 为选中的线路（可能为 null），results 为排好序的全部测速结果。 */
    data class Selection(val selected: RouteProbeResult?, val results: List<RouteProbeResult>)

    /** /__agy/api/powertools/network 返回的一项。kind 取值 "lan" / "vpn" / "public" 等，原样保留。 */
    data class DiscoveredRoute(val url: String, val kind: String)

    /** 取某个 origin 的会话 cookie：优先 CookieManager，本地网关模式下回落 SessionCookieStore。单测可替换。 */
    @Volatile
    var cookieProvider: (String) -> String? = { origin ->
        val webCookie = try { CookieManager.getInstance().getCookie(origin) } catch (_: Throwable) { null }
        val saved = SessionCookieStore.load()
        when {
            !webCookie.isNullOrBlank() && webCookie.contains("agy_session=") -> webCookie
            !saved.isNullOrEmpty() && !webCookie.isNullOrBlank() -> "$webCookie; agy_session=$saved"
            !saved.isNullOrEmpty() -> "agy_session=$saved"
            else -> webCookie
        }
    }

    /** 阻塞请求跑在这里；超时后直接 disconnect，不等阻塞调用自己返回。 */
    private val ioScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    // ---------------------------------------------------------------- 测速 / 选线

    fun timeoutFor(target: RouteOrigin, cellularOnly: Boolean = false): Long = when {
        target.kind != RouteKind.LAN -> PUBLIC_TIMEOUT_MS
        cellularOnly -> LAN_CELLULAR_TIMEOUT_MS
        target.origin.lowercase().startsWith("https://") -> LAN_HTTPS_TIMEOUT_MS
        else -> LAN_HTTP_TIMEOUT_MS
    }

    /** 判断是否是无 VPN 的私有 RFC1918 / 本地地址（纯蜂窝网络下直接跳过探测以提速冷启动）。 */
    fun isPrivateNonVPNLANOrigin(origin: String): Boolean {
        val host = try { URI(origin).host?.lowercase() } catch (_: Exception) { null } ?: return false
        if (host.startsWith("192.168.") || host.startsWith("10.") || host == "localhost" || host == "127.0.0.1" || host.endsWith(".local")) {
            return true
        }
        if (host.startsWith("172.")) {
            val parts = host.split('.')
            if (parts.size == 4) {
                val second = parts[1].toIntOrNull()
                if (second != null && second in 16..31) return true
            }
        }
        return false
    }

    /** GET origin + AgyEndpoints.PING，测一次延迟。对照 iOS probe：HTTP 200 即可达（不强制 body 为 {ok:true}）。 */
    suspend fun probe(origin: String, kind: RouteKind, timeoutMs: Long): RouteProbeResult {
        val unreachable = RouteProbeResult(origin = origin, kind = kind, reachable = false, latencyMs = null)
        // 明文只放行局域网（对照 iOS ATS NSAllowsLocalNetworking）：http://公网 一律视为不可达，不发请求
        if (!ServerConfig.isCleartextAllowed(origin)) return unreachable
        val conn = try {
            (URL(origin + AgyEndpoints.PING).openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = timeoutMs.toInt()
                readTimeout = timeoutMs.toInt()
                useCaches = false
                instanceFollowRedirects = false
                setRequestProperty("Cache-Control", "no-cache")
            }
        } catch (_: Exception) {
            return unreachable
        }
        val started = System.nanoTime()
        val call = ioScope.async {
            try {
                val code = conn.responseCode
                drain(conn, code)
                code
            } catch (_: Exception) {
                -1
            }
        }
        val code = withTimeoutOrNull(timeoutMs + PROBE_RESOURCE_SLACK_MS) { call.await() }
        if (code == null) {
            call.cancel()
            ioScope.async { runCatching { conn.disconnect() } }
            return unreachable
        }
        runCatching { conn.disconnect() }
        if (code != 200) return unreachable
        val elapsed = maxOf(1, Math.round((System.nanoTime() - started) / 1_000_000.0).toInt())
        return RouteProbeResult(origin = origin, kind = kind, reachable = true, latencyMs = elapsed)
    }

    /**
     * 并发探测 config.allOrigins（各自按 timeoutFor 的超时），按 iOS 规则排序并选线。
     * probeFn 可注入，默认真实网络探测。
     */
    suspend fun findBestRoute(
        config: ServerConfig,
        probeFn: ProbeFn = { o, k, t -> probe(o, k, t) },
        cellularOnly: Boolean = false,
    ): Selection {
        val targets = config.allOrigins
        if (targets.isEmpty()) return Selection(selected = null, results = emptyList())
        val results = coroutineScope {
            targets.map { t ->
                async {
                    if (cellularOnly && t.kind == RouteKind.LAN && isPrivateNonVPNLANOrigin(t.origin)) {
                        RouteProbeResult(origin = t.origin, kind = t.kind, reachable = false, latencyMs = null)
                    } else {
                        probeFn(t.origin, t.kind, timeoutFor(t, cellularOnly))
                    }
                }
            }.awaitAll()
        }
        val ordered = sortResults(results)
        return Selection(selected = selectBest(config.preferLAN, ordered), results = ordered)
    }

    /** 对照 iOS 排序：局域网在前；可达在前；局域网里 HTTPS 在 HTTP 前；最后按延迟升序。 */
    fun sortResults(results: List<RouteProbeResult>): List<RouteProbeResult> =
        results.sortedWith { a, b ->
            when {
                a.kind != b.kind -> if (a.kind == RouteKind.LAN) -1 else 1
                a.reachable != b.reachable -> if (a.reachable) -1 else 1
                else -> {
                    val aHttps = a.origin.lowercase().startsWith("https://")
                    val bHttps = b.origin.lowercase().startsWith("https://")
                    if (a.kind == RouteKind.LAN && aHttps != bHttps) {
                        if (aHttps) -1 else 1
                    } else {
                        (a.latencyMs ?: Int.MAX_VALUE).compareTo(b.latencyMs ?: Int.MAX_VALUE)
                    }
                }
            }
        }

    /** 对照 iOS 选线：preferLAN 且有可达局域网 → 最优局域网；否则可达公网；否则任一可达局域网；都不行 → null。 */
    fun selectBest(preferLAN: Boolean, ordered: List<RouteProbeResult>): RouteProbeResult? {
        val bestLAN = ordered.firstOrNull { it.kind == RouteKind.LAN && it.reachable }
        val bestPublic = ordered.firstOrNull { it.kind == RouteKind.PUBLIC_DOMAIN && it.reachable }
        return when {
            preferLAN && bestLAN != null -> bestLAN
            bestPublic != null -> bestPublic
            else -> bestLAN
        }
    }

    /**
     * 对照 iOS evaluateAndConnect 里的 shouldSwitch：强制切换或当前线路已不可达 → 切；
     * 开启局域网优先、目标是局域网、且当前在公网（或从 HTTP 局域网升级到 HTTPS 局域网）→ 切；否则不切。
     */
    fun shouldSwitch(
        forceSwitch: Boolean,
        currentStillAlive: Boolean,
        preferLAN: Boolean,
        target: RouteProbeResult,
        currentOrigin: String?,
        currentKind: RouteKind,
    ): Boolean {
        if (forceSwitch || !currentStillAlive) return true
        val upgradingToHttpsLan = target.kind == RouteKind.LAN &&
            target.origin.lowercase().startsWith("https://") &&
            !(currentOrigin?.lowercase()?.startsWith("https://") ?: false)
        return preferLAN && target.kind == RouteKind.LAN &&
            (currentKind == RouteKind.PUBLIC_DOMAIN || upgradingToHttpsLan)
    }

    /**
     * 选中的线路与当前页面同源时，是否仍需重新加载：最近一次主文档加载失败、且失败的正是这个 origin
     * （页面停在出错页，比如冷启动 initialUrl 失败后服务恢复）。
     */
    fun needsReloadAfterFailure(failedUrl: String?, targetOrigin: String): Boolean {
        val failedOrigin = originOf(failedUrl) ?: return false
        return failedOrigin.equals(targetOrigin, ignoreCase = true)
    }

    // ---------------------------------------------------------------- 局域网地址同步

    /** 用 WebView cookie 请求 origin + AgyEndpoints.NETWORK，拿到 Mac 上报的局域网/VPN 地址。失败返回空列表。 */
    suspend fun fetchDiscoveredRoutes(origin: String): List<DiscoveredRoute> = withContext(Dispatchers.IO) {
        val body = httpRequest(origin, AgyEndpoints.NETWORK, method = "GET", jsonBody = null) ?: return@withContext emptyList()
        parseDiscoveredRoutes(body)
    }

    /** 解析 /network 响应：{endpoints:[{url,kind}]}，丢掉没有 url 的项。对照 iOS fetchDiscoveredRoutes 里的 JS。 */
    fun parseDiscoveredRoutes(json: String): List<DiscoveredRoute> = try {
        val arr = JSONObject(json).optJSONArray("endpoints")
        if (arr == null) {
            emptyList()
        } else {
            (0 until arr.length()).mapNotNull { i ->
                val o = arr.optJSONObject(i) ?: return@mapNotNull null
                val url = if (o.isNull("url")) "" else o.optString("url", "")
                if (url.isEmpty()) null else DiscoveredRoute(url = url, kind = if (o.isNull("kind")) "" else o.optString("kind", ""))
            }
        }
    } catch (_: Exception) {
        emptyList()
    }

    /**
     * 把发现的地址合并进 config；无变化返回 null。对照 iOS AppViewModel.syncDiscoveredLANRoutes：
     * - 用 Mac 当前实时上报的临时局域网 IP 替换旧自动发现的过期 DHCP IP，避免无限累积；
     * - 始终保留用户手动输入/扫码保存的地址（manualLANURLs）、HTTPS 内网域名与当前正在使用的 activeOrigin；
     * - HTTPS 局域网地址排在最前，HTTP 在后；公网地址只在为空时自动填入。
     */
    fun mergeDiscoveredRoutes(
        config: ServerConfig,
        discovered: List<DiscoveredRoute>,
        activeOrigin: String? = null,
    ): ServerConfig? {
        if (discovered.isEmpty()) return null
        val discoveredLAN = mutableListOf<String>()
        var discoveredPublic: String? = null
        for (item in discovered) {
            // 服务端上报的 http://公网 也升级成 https://，与用户手填时的规则一致
            val norm = ServerConfig.normalizeSecureOrigin(item.url)?.origin ?: continue
            val isLAN = item.kind == "lan" || item.kind == "vpn" || ServerConfig.isLANOrigin(norm)
            if (isLAN) {
                if (discoveredLAN.none { it.equals(norm, ignoreCase = true) }) {
                    if (norm.lowercase().startsWith("https://")) discoveredLAN.add(0, norm) else discoveredLAN.add(norm)
                }
            } else if (discoveredPublic == null) {
                discoveredPublic = norm
            }
        }

        var publicURL = config.publicURL
        var changed = false
        if (publicURL.isEmpty() && discoveredPublic != null) {
            publicURL = discoveredPublic
            changed = true
        }

        var nextLan = config.lanURLs
        if (discoveredLAN.isNotEmpty()) {
            val manualSet = config.manualLANURLs.map { it.lowercase() }.toSet()
            val activeLower = activeOrigin?.lowercase()
            val preserved = config.lanURLs.filter { entry ->
                val lower = entry.lowercase()
                manualSet.contains(lower) ||
                    lower.startsWith("https://") ||
                    (activeLower != null && lower == activeLower)
            }
            val merged = mutableListOf<String>()
            fun appendUnique(u: String) {
                if (merged.none { it.equals(u, ignoreCase = true) }) merged.add(u)
            }
            discoveredLAN.filter { it.lowercase().startsWith("https://") }.forEach(::appendUnique)
            preserved.filter { it.lowercase().startsWith("https://") }.forEach(::appendUnique)
            preserved.filter { !it.lowercase().startsWith("https://") }.forEach(::appendUnique)
            discoveredLAN.filter { !it.lowercase().startsWith("https://") }.forEach(::appendUnique)
            if (merged != config.lanURLs) {
                nextLan = merged
                changed = true
            }
        }
        return if (changed) config.copy(publicURL = publicURL, lanURLs = nextLan) else null
    }

    // ---------------------------------------------------------------- 免密交接

    /** 在当前已登录的 origin 上 POST AgyEndpoints.HANDOFF_TOKEN {next}，换一次性 token（45s 有效）；失败返回 null。 */
    suspend fun requestHandoffToken(currentOrigin: String, nextPath: String): String? = withContext(Dispatchers.IO) {
        val payload = JSONObject().put("next", nextPath).toString()
        val body = httpRequest(currentOrigin, AgyEndpoints.HANDOFF_TOKEN, method = "POST", jsonBody = payload)
            ?: return@withContext null
        parseHandoffToken(body)
    }

    /** 解析 /handoff 响应 {token,next}；token 为空（服务端未启用会话）返回 null。 */
    fun parseHandoffToken(json: String): String? = try {
        val o = JSONObject(json)
        (if (o.isNull("token")) "" else o.optString("token", "")).trim().takeIf { it.isNotEmpty() }
    } catch (_: Exception) {
        null
    }

    /** targetOrigin + AgyEndpoints.HANDOFF_PAGE?t=<token>&next=<nextPath>（参数 URL 编码）。对照 iOS handoff 的 URLComponents。 */
    fun buildHandoffUrl(targetOrigin: String, token: String, nextPath: String): String =
        targetOrigin + AgyEndpoints.HANDOFF_PAGE + "?t=" + encode(token) + "&next=" + encode(sanitizeNextPath(nextPath))

    /**
     * 切换线路时 WebView 应加载的 URL：能拿到 token 就走交接页（免密、保留 /c/<id>），
     * 否则直接加载 targetOrigin + nextPath。currentOrigin 为 null 或与目标相同表示无需交接。
     * 对照 iOS WebViewControllerBridge.handoff(to:overridePath:)。
     */
    suspend fun resolveSwitchUrl(
        currentOrigin: String?,
        targetOrigin: String,
        nextPath: String,
        tokenFn: HandoffTokenFn = { o, p -> requestHandoffToken(o, p) },
    ): String {
        val path = sanitizeNextPath(nextPath)
        if (currentOrigin == null || currentOrigin.equals(targetOrigin, ignoreCase = true)) return targetOrigin + path
        val token = tokenFn(currentOrigin, path)
        return if (token.isNullOrEmpty()) targetOrigin + path else buildHandoffUrl(targetOrigin, token, path)
    }

    // ---------------------------------------------------------------- URL / 路径工具（纯函数）

    /** 对照 iOS currentPath() 的校验：只接受站内路径，拒绝 //host 与 /__agy/ 内部路径，否则回落到 "/"。 */
    fun sanitizeNextPath(raw: String?): String {
        val p = raw?.trim().orEmpty()
        if (!p.startsWith("/") || p.startsWith("//") || p.startsWith(AgyEndpoints.INTERNAL_PREFIX)) return "/"
        return p
    }

    /** 完整 URL 的 origin（scheme://host[:非默认端口]）；非 http(s) 返回 null。对照 iOS onPageLoaded 里的拼法。 */
    fun originOf(url: String?): String? {
        if (url.isNullOrBlank()) return null
        val lower = url.trim().lowercase()
        if (!lower.startsWith("http://") && !lower.startsWith("https://")) return null
        return ServerConfig.normalizeOrigin(url)
    }

    /** 完整 URL 的站内路径（含 query），解析失败为 "/"。 */
    fun pathOf(url: String?): String {
        if (url.isNullOrBlank()) return "/"
        return try {
            val u = URI(url.trim())
            val path = u.rawPath?.takeIf { it.isNotEmpty() } ?: "/"
            u.rawQuery?.let { "$path?$it" } ?: path
        } catch (_: Exception) {
            "/"
        }
    }

    /** 从 URL 或路径里提取对话路径 /c/<id>（去掉子路径、query、fragment）；不是对话页返回 null。 */
    fun conversationPathOf(urlOrPath: String?): String? {
        val id = conversationIdOf(urlOrPath) ?: return null
        return "/c/$id"
    }

    /** 从 URL 或路径里提取对话 id；对照 iOS dismissEndedLiveActivityIfConversation 的解析。 */
    fun conversationIdOf(urlOrPath: String?): String? {
        if (urlOrPath.isNullOrBlank()) return null
        val path = if (urlOrPath.startsWith("/")) urlOrPath.substringBefore('#').substringBefore('?') else pathOf(urlOrPath).substringBefore('?')
        if (!path.startsWith("/c/")) return null
        return path.removePrefix("/c/").split('/').firstOrNull()?.takeIf { it.isNotEmpty() }
    }

    // ---------------------------------------------------------------- HTTP

    private fun encode(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")

    /** 带 WebView cookie 的同步请求；2xx 返回 body，其他（含 302 跳登录）返回 null。必须在 IO 线程调用。 */
    private fun httpRequest(origin: String, path: String, method: String, jsonBody: String?): String? {
        // 不允许明文的 origin 直接拒绝：会话 cookie 不能走公网明文
        if (!ServerConfig.isCleartextAllowed(origin)) return null
        var conn: HttpURLConnection? = null
        return try {
            conn = (URL(origin + path).openConnection() as HttpURLConnection).apply {
                requestMethod = method
                connectTimeout = API_TIMEOUT_MS.toInt()
                readTimeout = API_TIMEOUT_MS.toInt()
                useCaches = false
                instanceFollowRedirects = false
                setRequestProperty("Accept", "application/json")
                cookieProvider(origin)?.takeIf { it.isNotBlank() }?.let { setRequestProperty("Cookie", it) }
                if (jsonBody != null) {
                    doOutput = true
                    setRequestProperty("Content-Type", "application/json")
                }
            }
            if (jsonBody != null) conn.outputStream.use { it.write(jsonBody.toByteArray(Charsets.UTF_8)) }
            val code = conn.responseCode
            if (code !in 200..299) {
                drain(conn, code)
                null
            } else {
                conn.inputStream.use { it.readBytes().toString(Charsets.UTF_8) }
            }
        } catch (_: Exception) {
            null
        } finally {
            runCatching { conn?.disconnect() }
        }
    }

    private fun drain(conn: HttpURLConnection, code: Int) {
        runCatching {
            val s = if (code >= 400) conn.errorStream else conn.inputStream
            s?.use { it.readBytes() }
        }
    }
}
