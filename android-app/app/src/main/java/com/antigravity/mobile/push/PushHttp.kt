package com.antigravity.mobile.push

import android.webkit.CookieManager
import com.antigravity.mobile.model.ServerConfig
import com.antigravity.mobile.offline.SessionCookieStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/**
 * push 模块自用的原生 HTTP（不依赖 WebView 和 router）。
 * 鉴权按看板 #4：只带 CookieManager 里的 agy_session，不带 Origin/Referer（HttpURLConnection 默认不加）。
 * 明文 HTTP 只允许局域网（看板 #29，对照 iOS ATS 的 NSAllowsLocalNetworking）：
 * ServerConfig.isCleartextAllowed=false 的地址不发请求，直接返回 blocked，也就不会带上会话 cookie。
 */
internal object PushHttp {
    const val SESSION_COOKIE = "agy_session"
    private const val MAX_BODY_BYTES = 256 * 1024

    const val MSG_CLEARTEXT_BLOCKED = "已拒绝通过不安全的 HTTP 连接公网地址，请改用 HTTPS"

    data class Response(
        val code: Int,
        val body: String,
        val networkError: String?,
        /** 公网明文 HTTP 被拦下，请求没有发出。 */
        val blocked: Boolean = false,
    ) {
        val isSuccess: Boolean get() = !blocked && networkError == null && code in 200..299
        fun json(): JSONObject? = try { JSONObject(body) } catch (_: Exception) { null }
    }

    /** 从 Cookie 头里取指定 cookie 的值；纯函数，便于单测。 */
    fun extractCookie(cookieHeader: String?, name: String): String? {
        if (cookieHeader.isNullOrBlank()) return null
        return cookieHeader.split(';')
            .map { it.trim() }
            .firstOrNull { it.startsWith("$name=") }
            ?.substringAfter('=')
            ?.takeIf { it.isNotEmpty() }
    }

    fun sessionCookie(origin: String): String? {
        val fromWeb = try {
            extractCookie(CookieManager.getInstance().getCookie(origin), SESSION_COOKIE)
        } catch (_: Throwable) {
            null // 没有 WebView 实现（极少数设备/更新中）时不崩
        }
        return fromWeb ?: SessionCookieStore.load()
    }

    fun defaultTimeoutMs(origin: String): Int =
        if (runCatching { ServerConfig.isLANOrigin(origin) }.getOrDefault(false)) 3_000 else 8_000

    suspend fun get(origin: String, path: String, timeoutMs: Int = defaultTimeoutMs(origin)): Response =
        request("GET", origin, path, null, timeoutMs)

    suspend fun postJson(origin: String, path: String, body: JSONObject, timeoutMs: Int = defaultTimeoutMs(origin)): Response =
        request("POST", origin, path, body.toString(), timeoutMs)

    private suspend fun request(method: String, origin: String, path: String, body: String?, timeoutMs: Int): Response =
        withContext(Dispatchers.IO) {
            val base = origin.trim().trimEnd('/')
            if (!ServerConfig.isCleartextAllowed(base + path)) {
                return@withContext Response(0, "", null, blocked = true)
            }
            val conn = try {
                URL(base + path).openConnection() as HttpURLConnection
            } catch (e: Exception) {
                return@withContext Response(0, "", e.message ?: "服务器地址无效")
            }
            try {
                conn.requestMethod = method
                conn.connectTimeout = timeoutMs
                conn.readTimeout = timeoutMs
                conn.instanceFollowRedirects = false
                conn.useCaches = false
                conn.setRequestProperty("Accept", "application/json")
                sessionCookie(base)?.let { conn.setRequestProperty("Cookie", "$SESSION_COOKIE=$it") }
                if (body != null) {
                    val bytes = body.toByteArray(Charsets.UTF_8)
                    conn.doOutput = true
                    conn.setRequestProperty("Content-Type", "application/json; charset=utf-8")
                    conn.setFixedLengthStreamingMode(bytes.size)
                    conn.outputStream.use { it.write(bytes) }
                }
                val code = conn.responseCode
                val stream = if (code >= 400) conn.errorStream else conn.inputStream
                val text = stream?.use { s ->
                    val buf = s.readNBytesCompat(MAX_BODY_BYTES)
                    String(buf, Charsets.UTF_8)
                }.orEmpty()
                Response(code, text, null)
            } catch (e: Exception) {
                Response(0, "", e.message ?: e.javaClass.simpleName)
            } finally {
                conn.disconnect()
            }
        }

    private fun java.io.InputStream.readNBytesCompat(limit: Int): ByteArray {
        val out = java.io.ByteArrayOutputStream()
        val buf = ByteArray(8 * 1024)
        while (out.size() < limit) {
            val n = read(buf, 0, minOf(buf.size, limit - out.size()))
            if (n < 0) break
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }

    /** 把失败的响应转成给用户看的中文提示。 */
    fun describeFailure(resp: Response, fallback: String): String {
        if (resp.blocked) return MSG_CLEARTEXT_BLOCKED
        resp.networkError?.let { return "连不上服务器，请检查网络后重试" }
        val serverMsg = resp.json()?.optString("error", "")?.trim().orEmpty()
        return when {
            resp.code == 401 || resp.code == 403 -> serverMsg.ifEmpty { "登录已失效，请在页面里重新登录后再试" }
            serverMsg.isNotEmpty() -> serverMsg
            resp.code in 300..399 -> "登录已失效，请在页面里重新登录后再试"
            else -> "$fallback（服务器返回 ${resp.code}）"
        }
    }
}
