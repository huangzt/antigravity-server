package com.antigravity.mobile.router

import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.model.RouteOrigin
import com.antigravity.mobile.model.RouteProbeResult
import com.antigravity.mobile.model.ServerConfig

/**
 * 选线 / 同步局域网地址 / 一次性 token 交接。对照 ios-app/Sources/Services/NetworkRouter.swift，
 * 以及 WebViewContainer.swift 里的 handoff()、fetchDiscoveredRoutes()。
 *
 * 与 iOS 的差异：iOS 在 WKWebView 里跑 fetch 以带上会话 cookie；Android 可直接用
 * android.webkit.CookieManager.getInstance().getCookie(origin) 拿到 WebView 的 cookie，在原生侧发请求，
 * 所以这里的方法都不依赖 WebView 实例。HTTP 用 HttpURLConnection（零依赖），全部在 Dispatchers.IO 上执行。
 *
 * 所有方法都是桩：TODO(router) 实现。桩一律返回“不可达 / 无结果”，保证上层照常运行。
 */
object NetworkRouter {
    /** 对照 iOS 超时：HTTP 局域网 0.6s，HTTPS 局域网 0.9s，公网 2.5s。 */
    const val LAN_HTTP_TIMEOUT_MS = 600L
    const val LAN_HTTPS_TIMEOUT_MS = 900L
    const val PUBLIC_TIMEOUT_MS = 2500L

    /** findBestRoute 的结果：selected 为选中的线路（可能为 null），results 为排好序的全部测速结果。 */
    data class Selection(val selected: RouteProbeResult?, val results: List<RouteProbeResult>)

    /** /__agy/api/powertools/network 返回的一项。kind 取值 "lan" / "vpn" / "public" 等，原样保留。 */
    data class DiscoveredRoute(val url: String, val kind: String)

    fun timeoutFor(target: RouteOrigin): Long {
        // TODO(router): 按 iOS 规则区分 HTTP/HTTPS 局域网
        return if (target.kind == RouteKind.LAN) LAN_HTTP_TIMEOUT_MS else PUBLIC_TIMEOUT_MS
    }

    /** GET origin + AgyEndpoints.PING，测一次延迟。 */
    suspend fun probe(origin: String, kind: RouteKind, timeoutMs: Long): RouteProbeResult {
        // TODO(router)
        return RouteProbeResult(origin = origin, kind = kind, reachable = false, latencyMs = null)
    }

    /** 并发探测 config.allOrigins，按 iOS 规则排序并选线（preferLAN 时优先最快的局域网）。 */
    suspend fun findBestRoute(config: ServerConfig): Selection {
        // TODO(router)
        return Selection(selected = null, results = emptyList())
    }

    /** 用 WebView cookie 请求 origin + AgyEndpoints.NETWORK，拿到 Mac 上报的局域网/VPN 地址。 */
    suspend fun fetchDiscoveredRoutes(origin: String): List<DiscoveredRoute> {
        // TODO(router)
        return emptyList()
    }

    /** 把发现的地址合并进 config.lanURLs；无变化返回 null。对照 AppViewModel.syncDiscoveredLANRoutes。 */
    fun mergeDiscoveredRoutes(config: ServerConfig, discovered: List<DiscoveredRoute>): ServerConfig? {
        // TODO(router)
        return null
    }

    /** 在当前已登录的 origin 上 POST AgyEndpoints.HANDOFF_TOKEN {next}，换一次性 token；失败返回 null。 */
    suspend fun requestHandoffToken(currentOrigin: String, nextPath: String): String? {
        // TODO(router)
        return null
    }

    /** targetOrigin + AgyEndpoints.HANDOFF_PAGE?t=<token>&next=<nextPath>（参数需 URL 编码）。 */
    fun buildHandoffUrl(targetOrigin: String, token: String, nextPath: String): String {
        // TODO(router)
        return targetOrigin + nextPath
    }

    /**
     * 切换线路时 WebView 应加载的 URL：能拿到 token 就走交接页（免密、保留 /c/<id>），
     * 否则直接加载 targetOrigin + nextPath。currentOrigin 为 null 表示当前没有已登录页面。
     */
    suspend fun resolveSwitchUrl(currentOrigin: String?, targetOrigin: String, nextPath: String): String {
        // TODO(router): requestHandoffToken + buildHandoffUrl
        return targetOrigin + nextPath
    }
}
