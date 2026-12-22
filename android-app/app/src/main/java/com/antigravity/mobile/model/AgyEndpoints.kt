package com.antigravity.mobile.model

/** antigravity-server 上壳会用到的路径（与 iOS 端保持一致）。新增端点请加在这里，不要散落字符串。 */
object AgyEndpoints {
    /** 所有服务端内部路径的前缀；深链不允许指向这里。 */
    const val INTERNAL_PREFIX = "/__agy/"
    /** GET，测速用，200 + {"ok":true}。对照 NetworkRouter.swift。 */
    const val PING = "/__agy/api/powertools/ping"
    /** GET，返回 Mac 当前局域网/VPN 地址列表。对照 WebViewContainer.fetchDiscoveredRoutes。 */
    const val NETWORK = "/__agy/api/powertools/network"
    /** POST {next}，在当前已登录 origin 上换取一次性交接 token。 */
    const val HANDOFF_TOKEN = "/__agy/api/powertools/handoff"
    /** GET ?t=<token>&next=<path>，在目标 origin 上用 token 免密登录并跳到 next。 */
    const val HANDOFF_PAGE = "/__agy/handoff"
    /** GET，返回离线前端资源清单（schemaVersion/bundleVersion/mainJsPath/csrfToken/preloadPaths）。 */
    const val MOBILE_MANIFEST = "/__agy/api/mobile/manifest"
    /** 登录页；扫码得到的 /__agy/login?t=... 是注册/登录链接。 */
    const val LOGIN = "/__agy/login"
    // FCM（接口约定见看板 #4 与 docs/android-fcm-push.md；鉴权用 WebView 的 agy_session cookie，不带 Origin/Referer）
    /** POST {token,label,platform:"android"} → {ok,fcmConfigured,deviceCount} */
    const val FCM_REGISTER = "/__agy/api/push/fcm/register"
    /** POST {token} → {ok,deviceCount} */
    const val FCM_UNREGISTER = "/__agy/api/push/fcm/unregister"
    /** POST {token?,url?} → {ok,sent} | 502 {error} */
    const val FCM_TEST = "/__agy/api/push/fcm/test"
    /** GET → 含 fcmConfigured、fcmDeviceCount */
    const val PUSH_CONFIG = "/__agy/api/push/config"
}
