package com.antigravity.mobile.model

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject
import java.net.URI

/** 对照 ios-app/Sources/Models/ServerConfig.swift `RouteKind`。wireName 用于 JSON 持久化。 */
enum class RouteKind(val wireName: String, val displayName: String) {
    LAN("lan", "局域网直连"),
    PUBLIC_DOMAIN("publicDomain", "公网域名");

    companion object {
        fun fromWire(raw: String?): RouteKind = entries.firstOrNull { it.wireName == raw } ?: PUBLIC_DOMAIN
    }
}

/** 对照 iOS `RouteProbeResult`：一次测速的结果。 */
data class RouteProbeResult(
    val origin: String,
    val kind: RouteKind,
    val reachable: Boolean,
    val latencyMs: Int?,
) {
    val displayHost: String
        get() = origin.removePrefix("https://").removePrefix("http://")
}

/** ServerConfig.normalizeSecureOrigin 的结果；upgraded = 原地址是不允许明文的 http://，已改成 https://。 */
data class SecureOrigin(val origin: String, val upgraded: Boolean)

/** 对照 iOS `allOrigins` 里的 (origin, kind) 元组。 */
data class RouteOrigin(val origin: String, val kind: RouteKind)

/**
 * 服务器配置，对照 iOS `ServerConfig`，用 SharedPreferences 持久化（JSON 一个 key）。
 *
 * - publicURL：公网域名（已规范化的 origin，如 https://agy.example.com）
 * - lanURLs：局域网地址列表（规范化 origin，如 http://192.168.1.8:8080）
 * - lastActiveOrigin：当前/上次生效的地址
 * - lastConversationPath：上次打开的对话路径，形如 /c/<id>（Android 新增，iOS 靠 WKWebView 自身恢复）
 * - liveActivityEnabled：沿用 iOS 字段名，Android 上对应 AgentStatusNotifier 的常驻状态通知开关
 */
data class ServerConfig(
    val publicURL: String = "",
    val lanURLs: List<String> = emptyList(),
    val preferLAN: Boolean = true,
    val pushEnabled: Boolean = true,
    val liveActivityEnabled: Boolean = true,
    val lastActiveOrigin: String? = null,
    val lastConversationPath: String? = null,
) {
    val hasAnyRoute: Boolean
        get() = publicURL.isNotEmpty() || lanURLs.isNotEmpty()

    /** 局域网在前、公网在后，去重后的全部候选 origin。 */
    val allOrigins: List<RouteOrigin>
        get() {
            val list = mutableListOf<RouteOrigin>()
            val seen = HashSet<String>()
            for (u in lanURLs) {
                val norm = normalizeOrigin(u) ?: continue
                if (seen.add(norm)) list += RouteOrigin(norm, RouteKind.LAN)
            }
            normalizeOrigin(publicURL)?.let { pub ->
                if (seen.add(pub)) list += RouteOrigin(pub, RouteKind.PUBLIC_DOMAIN)
            }
            return list
        }

    fun routeKind(origin: String): RouteKind {
        val norm = normalizeOrigin(origin) ?: origin
        if (lanURLs.any { it.equals(norm, ignoreCase = true) }) return RouteKind.LAN
        if (publicURL.isNotEmpty() && publicURL.equals(norm, ignoreCase = true)) return RouteKind.PUBLIC_DOMAIN
        return if (isLANOrigin(norm)) RouteKind.LAN else RouteKind.PUBLIC_DOMAIN
    }

    /**
     * 把配置里不允许明文的 http:// 地址（公网域名）升级成 https://；无变化时返回自身。
     * 用于启动时迁移旧数据（之前保存过 http://公网域名 的情况）。
     */
    fun secured(): ServerConfig {
        val pub = publicURL.takeIf { it.isNotEmpty() }?.let { upgradeToHttpsIfNeeded(it) } ?: publicURL
        val lans = lanURLs.map { upgradeToHttpsIfNeeded(it) }.distinctBy { it.lowercase() }
        val last = lastActiveOrigin?.let { upgradeToHttpsIfNeeded(it) }
        val next = copy(publicURL = pub, lanURLs = lans, lastActiveOrigin = last)
        return if (next == this) this else next
    }

    fun toJson(): String = JSONObject().apply {
        put("publicURL", publicURL)
        put("lanURLs", JSONArray(lanURLs))
        put("preferLAN", preferLAN)
        put("pushEnabled", pushEnabled)
        put("liveActivityEnabled", liveActivityEnabled)
        lastActiveOrigin?.let { put("lastActiveOrigin", it) }
        lastConversationPath?.let { put("lastConversationPath", it) }
    }.toString()

    fun save(context: Context) {
        prefs(context).edit().putString(STORAGE_KEY, toJson()).apply()
    }

    companion object {
        const val PREFS_NAME = "agy_mobile"
        const val STORAGE_KEY = "agy_mobile_server_config_v1"

        private fun prefs(context: Context) =
            context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

        fun load(context: Context): ServerConfig =
            prefs(context).getString(STORAGE_KEY, null)?.let(::fromJson) ?: ServerConfig()

        fun fromJson(json: String): ServerConfig? = try {
            val o = JSONObject(json)
            val lan = o.optJSONArray("lanURLs")
            ServerConfig(
                publicURL = o.optString("publicURL", ""),
                lanURLs = if (lan == null) emptyList() else List(lan.length()) { lan.optString(it) }.filter { it.isNotEmpty() },
                preferLAN = o.optBoolean("preferLAN", true),
                pushEnabled = o.optBoolean("pushEnabled", true),
                liveActivityEnabled = o.optBoolean("liveActivityEnabled", true),
                lastActiveOrigin = o.optString("lastActiveOrigin").takeIf { it.isNotEmpty() },
                lastConversationPath = o.optString("lastConversationPath").takeIf { it.startsWith("/c/") },
            )
        } catch (_: Exception) {
            null
        }

        private val LAN_PREFIXES = listOf("192.168.", "10.", "172.", "100.", "127.", "localhost")

        /** 对照 iOS `normalizeOrigin`：补协议（局域网补 http，其他补 https），只保留 scheme://host[:非默认端口]。 */
        fun normalizeOrigin(raw: String): String? {
            var s = raw.trim()
            if (s.isEmpty()) return null
            if (!s.contains("://")) {
                val lower = s.lowercase()
                val isLikelyLAN = LAN_PREFIXES.any { lower.startsWith(it) } || lower.contains(".local")
                s = (if (isLikelyLAN) "http://" else "https://") + s
            }
            val uri = try { URI(s) } catch (_: Exception) { return null }
            val scheme = uri.scheme?.lowercase() ?: return null
            if (scheme != "http" && scheme != "https") return null
            val host = uri.host?.takeIf { it.isNotEmpty() } ?: return null
            val port = uri.port
            val isDefaultPort = port == -1 || (scheme == "http" && port == 80) || (scheme == "https" && port == 443)
            return if (isDefaultPort) "$scheme://$host" else "$scheme://$host:$port"
        }

        /**
         * 明文 HTTP 只放行局域网（对照 iOS ATS 的 NSAllowsLocalNetworking）：
         * https 一律放行；http 仅当 isLANOrigin 或主机名不带点（如 http://mymac:8080，ATS 同样视为本地）时放行；
         * 其他 scheme（含 ws/file/javascript/about）返回 false。
         */
        fun isCleartextAllowed(url: String): Boolean {
            val s = url.trim()
            val uri = try { URI(s) } catch (_: Exception) { return false }
            return when (uri.scheme?.lowercase()) {
                "https" -> !uri.host.isNullOrEmpty()
                "http" -> {
                    val host = uri.host?.lowercase()?.takeIf { it.isNotEmpty() } ?: return false
                    isLANOrigin(s) || (!host.contains('.') && !host.contains(':'))
                }
                else -> false
            }
        }

        /** 规范化后，把不允许明文的 http:// 公网地址升级成 https://（保留主机和端口）；无效地址返回 null。 */
        fun normalizeSecureOrigin(raw: String): SecureOrigin? {
            val norm = normalizeOrigin(raw) ?: return null
            if (isCleartextAllowed(norm)) return SecureOrigin(norm, upgraded = false)
            return SecureOrigin("https://" + norm.substringAfter("://"), upgraded = true)
        }

        /** 已规范化的 origin 需要时升级成 https://；不是合法地址则原样返回。 */
        fun upgradeToHttpsIfNeeded(origin: String): String = normalizeSecureOrigin(origin)?.origin ?: origin

        /** 对照 iOS `isLANOrigin`。 */
        fun isLANOrigin(origin: String): Boolean {
            val host = try { URI(origin).host?.lowercase() } catch (_: Exception) { null } ?: return false
            return host.startsWith("192.168.") || host.startsWith("10.") || host.startsWith("172.") ||
                host.startsWith("100.") || host == "localhost" || host == "127.0.0.1" || host.endsWith(".local")
        }
    }
}
