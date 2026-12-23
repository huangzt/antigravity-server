package com.antigravity.mobile.web

import com.antigravity.mobile.model.ServerConfig
import org.json.JSONObject
import java.net.URI

/**
 * WebView 导航、origin 白名单、明文拦截与注入脚本的纯函数集合（不依赖 android.*，可直接跑 JVM 单测）。
 * 对照 ios-app/Sources/Views/WebViewContainer.swift。
 */
object WebPolicy {

    enum class NavigationDecision {
        /** 允许在 WebView 内正常加载。 */
        ALLOW,
        /** 交给系统浏览器或外部应用打开（站外链接、target="_blank"、mailto/tel 等）。 */
        OPEN_EXTERNAL,
        /** 主文档试图通过不安全的明文 HTTP 访问公网地址，必须拦截并提示。 */
        BLOCK_CLEARTEXT,
        /** 自定义协议 antigravity:// 深链，交给 AppViewModel 处理。 */
        HANDLE_DEEP_LINK,
    }

    /** 提取 http(s) URL 的规范化 origin（小写 scheme/host，去掉默认端口 80/443）。 */
    fun originOf(url: String?): String? {
        val raw = url?.trim().orEmpty()
        if (raw.isEmpty()) return null
        val uri = try { URI(raw) } catch (_: Exception) { return null }
        val scheme = uri.scheme?.lowercase() ?: return null
        if (scheme != "http" && scheme != "https") return null
        val host = uri.host?.lowercase()?.takeIf { it.isNotEmpty() } ?: return null
        val port = uri.port
        val isDefault = port == -1 || (scheme == "http" && port == 80) || (scheme == "https" && port == 443)
        return if (isDefault) "$scheme://$host" else "$scheme://$host:$port"
    }

    /** 规范化受信 origin 集合（用于白名单判断和 addDocumentStartJavaScript 规则）。 */
    fun normalizeAllowedOrigins(origins: Collection<String>): Set<String> =
        origins.mapNotNull { originOf(it) ?: ServerConfig.normalizeOrigin(it)?.lowercase() }.toSet()

    /** 判断给定 URL 或 origin 是否在受信服务器 origin 白名单内。 */
    fun isTrustedOrigin(urlOrOrigin: String?, allowedOrigins: Collection<String>): Boolean {
        val origin = originOf(urlOrOrigin) ?: return false
        if (allowedOrigins.isEmpty()) return false
        val trusted = normalizeAllowedOrigins(allowedOrigins)
        return origin in trusted
    }

    /**
     * 判断主文档是否允许加载该 URL 的传输协议（对照 iOS ATS NSAllowsLocalNetworking）：
     * - https 一律放行
     * - http 仅当 ServerConfig.isCleartextAllowed(url) 为 true（私有 IP、localhost、*.local、无点主机名）
     * - about:blank 放行
     */
    fun isMainFrameCleartextAllowed(url: String?): Boolean {
        val raw = url?.trim().orEmpty()
        if (raw.isEmpty()) return false
        if (raw.equals("about:blank", ignoreCase = true)) return true
        val uri = try { URI(raw) } catch (_: Exception) { return false }
        val scheme = uri.scheme?.lowercase() ?: return false
        return when (scheme) {
            "https" -> true
            "http" -> ServerConfig.isCleartextAllowed(raw)
            else -> false
        }
    }

    /**
     * 判断主文档导航动作的归属：
     * 1. antigravity:// → HANDLE_DEEP_LINK
     * 2. about:/data:/blob: → ALLOW
     * 3. 其他非 http(s) scheme（mailto:/tel: 等）→ OPEN_EXTERNAL
     * 4. 新窗口（target="_blank"）→ OPEN_EXTERNAL（对照 iOS createWebViewWith）
     * 5. 主文档 http:// 且不在局域网白名单 → BLOCK_CLEARTEXT（防止公网明文泄露会话）
     * 6. 不在受信服务器 origin 白名单内 → OPEN_EXTERNAL（站外链接交给系统浏览器）
     * 7. 其余 → ALLOW
     */
    fun decideNavigation(
        url: String?,
        allowedOrigins: Collection<String>,
        isNewWindow: Boolean = false,
    ): NavigationDecision {
        val raw = url?.trim().orEmpty()
        if (raw.isEmpty()) return NavigationDecision.ALLOW
        val uri = try { URI(raw) } catch (_: Exception) { return NavigationDecision.ALLOW }
        val scheme = uri.scheme?.lowercase() ?: return NavigationDecision.ALLOW

        if (scheme == "antigravity") return NavigationDecision.HANDLE_DEEP_LINK
        if (scheme == "about" || scheme == "data" || scheme == "blob") return NavigationDecision.ALLOW
        if (scheme != "http" && scheme != "https") return NavigationDecision.OPEN_EXTERNAL

        if (isNewWindow) {
            return NavigationDecision.OPEN_EXTERNAL
        }

        if (scheme == "http" && !ServerConfig.isCleartextAllowed(raw)) {
            return NavigationDecision.BLOCK_CLEARTEXT
        }

        if (!isTrustedOrigin(raw, allowedOrigins)) {
            return NavigationDecision.OPEN_EXTERNAL
        }

        return NavigationDecision.ALLOW
    }

    /** 构造 SPA 原地跳转脚本（对照 iOS WebViewContainer.navigateInPlace）。返回 'same' | 'router' | 'fallback'。 */
    fun buildInPlaceNavigateScript(path: String): String {
        val cleanPath = if (path.startsWith("/")) path else "/"
        val quotedPath = JSONObject.quote(cleanPath)
        return """
            (function () {
              var targetPath = $quotedPath;
              var cur = (location.pathname || '/') + (location.search || '');
              if (cur === targetPath) return 'same';
              var shouldReplace = (location.pathname || '/').indexOf('/c/') === 0;
              if (window.__agyRouter && typeof window.__agyRouter.navigate === 'function') {
                try {
                  var m = targetPath.match(/^\/c\/([^/?#]+)$/);
                  if (m) {
                    window.__agyRouter.navigate({
                      to: '/c/${'$'}cascadeId',
                      params: { cascadeId: decodeURIComponent(m[1]) },
                      replace: shouldReplace
                    });
                  } else {
                    window.__agyRouter.navigate({ to: targetPath, replace: shouldReplace });
                  }
                  return 'router';
                } catch (e) {}
              }
              return 'fallback';
            })();
        """.trimIndent()
    }

    /** 构造扫码免密登录自动提交脚本（对照 iOS WebViewContainer.autoSubmitEnrollmentFormIfMatches）。 */
    fun buildAutoSubmitEnrollmentScript(token: String): String {
        val quoted = JSONObject.quote(token)
        return """
            (function () {
              var expectedToken = $quoted;
              if (!expectedToken) return false;
              var form = document.querySelector('form[action="/__agy/login"]');
              var input = form && form.querySelector('input[name="t"]');
              if (form && input && input.value === expectedToken) {
                form.submit();
                return true;
              }
              return false;
            })();
        """.trimIndent()
    }

    /** 构造网络恢复自愈脚本：派发 online/focus 事件、原地重拉未加载成功的同源样式表、空容器重载，并在 0ms/1200ms/3000ms 去重检查卡住的断连横幅。对照 iOS notifyNetworkRecovered。 */
    fun buildNetworkRecoveredScript(): String = """
        (function () {
          try { window.dispatchEvent(new Event('online')); } catch (e) {}
          try { window.dispatchEvent(new Event('focus')); } catch (e) {}
          try { window.dispatchEvent(new CustomEvent('agy-network-recovered')); } catch (e) {}
          try { if (typeof window.__agyPowertoolsRefresh === 'function') window.__agyPowertoolsRefresh(); } catch (e) {}
          try {
            var links = document.querySelectorAll('link[rel~="stylesheet"]');
            for (var i = 0; i < links.length; i++) {
              var l = links[i];
              if (!l.href || l.href.indexOf(location.origin) !== 0 || l.sheet) continue;
              if (l.dataset && l.dataset.agyRetrying === '1') continue;
              if (l.dataset) l.dataset.agyRetrying = '1';
              (function(orig) {
                var clone = orig.cloneNode(false);
                clone.removeAttribute('data-agy-retrying');
                clone.addEventListener('load', function() {
                  if (orig.parentNode) orig.parentNode.removeChild(orig);
                }, { once: true });
                clone.addEventListener('error', function() {
                  if (orig.dataset) orig.dataset.agyRetrying = '';
                  if (clone.parentNode) clone.parentNode.removeChild(clone);
                }, { once: true });
                if (orig.parentNode) orig.parentNode.insertBefore(clone, orig.nextSibling);
              })(l);
            }
          } catch (e) {}
          try {
            var root = document.getElementById('root');
            if (location.pathname.indexOf('/__agy/') !== 0 && root && root.children.length === 0) {
              window.location.reload();
              return;
            }
          } catch (e) {}
          function recoverIfLostBanner() {
            try {
              if (location.pathname.indexOf('/__agy/') === 0) return;
              var bodyText = (document.body && document.body.textContent) || '';
              var hasLostConn = bodyText.indexOf('Lost connection to the language server') !== -1
                || bodyText.indexOf('Failed to establish WebSocket connection') !== -1
                || bodyText.indexOf('与语言服务器断开连接') !== -1
                || bodyText.indexOf('建立 WebSocket 连接失败') !== -1;
              if (!hasLostConn) {
                var candidateBanners = document.querySelectorAll('div[data-testid="feature-banner"]');
                for (var k = 0; k < candidateBanners.length; k++) {
                  var ct = (candidateBanners[k].textContent || '').toLowerCase();
                  if (ct.indexOf('lost connection') !== -1 || ct.indexOf('failed to establish websocket') !== -1 || ct.indexOf('与语言服务器断开连接') !== -1) {
                    hasLostConn = true;
                    break;
                  }
                }
              }
              if (!hasLostConn) return;
              fetch('/__agy/api/powertools/ping', { cache: 'no-store' }).then(function(r) {
                if (!r || !r.ok) return;
                var banners = document.querySelectorAll('div[data-testid="feature-banner"]');
                for (var j = 0; j < banners.length; j++) {
                  var bt = (banners[j].textContent || '').toLowerCase();
                  if (bt.indexOf('lost connection') !== -1 || bt.indexOf('failed to establish websocket') !== -1 || bt.indexOf('与语言服务器断开连接') !== -1) {
                    banners[j].style.setProperty('display', 'none', 'important');
                  }
                }
                var composer = document.querySelector('[contenteditable="true"]');
                var hasDraft = composer && (composer.textContent || '').trim().length > 0;
                var lastAt = parseInt(sessionStorage.getItem('agy_ws_recover_at') || '0', 10);
                if (!hasDraft && Date.now() - lastAt > 12000) {
                  sessionStorage.setItem('agy_ws_recover_at', String(Date.now()));
                  window.location.reload();
                }
              }).catch(function() {});
            } catch (e) {}
          }
          recoverIfLostBanner();
          try {
            if (Array.isArray(window.__agyRecoverTimers)) {
              for (var t = 0; t < window.__agyRecoverTimers.length; t++) {
                clearTimeout(window.__agyRecoverTimers[t]);
              }
            }
            window.__agyRecoverTimers = [
              setTimeout(recoverIfLostBanner, 1200),
              setTimeout(recoverIfLostBanner, 3000)
            ];
          } catch (e) {}
        })();
    """.trimIndent()

    /** 构造回顶脚本（对照 iOS WebViewContainer.scrollToTop）。 */
    fun buildScrollToTopScript(): String = """
        (function () {
          function isVisible(el) {
            if (!el) return false;
            var st = getComputedStyle(el);
            if (st.display === 'none' || st.visibility === 'hidden' || st.opacity === '0') return false;
            var r = el.getBoundingClientRect();
            return r.width > 40 && r.height > 40;
          }
          function isScrollable(el) {
            if (!el || !isVisible(el)) return false;
            return el.scrollHeight > el.clientHeight + 4 && el.scrollTop > 1;
          }
          var best = null;
          var bestArea = 0;
          var nodes = document.querySelectorAll('*');
          for (var i = 0; i < nodes.length; i++) {
            var el = nodes[i];
            if (!isScrollable(el)) continue;
            var r = el.getBoundingClientRect();
            var area = r.width * r.height;
            if (area > bestArea) {
              bestArea = area;
              best = el;
            }
          }
          if (best) {
            best.scrollTo({ top: 0, behavior: 'smooth' });
            return true;
          }
          if (window.scrollY > 1) {
            window.scrollTo({ top: 0, behavior: 'smooth' });
            return true;
          }
          return false;
        })();
    """.trimIndent()
}
