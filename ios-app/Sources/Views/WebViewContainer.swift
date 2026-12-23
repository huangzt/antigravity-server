import SwiftUI
import UIKit
import WebKit

@MainActor
private final class WeakScriptMessageHandler: NSObject, WKScriptMessageHandler {
    weak var delegate: WKScriptMessageHandler?
    init(_ delegate: WKScriptMessageHandler) {
        self.delegate = delegate
    }
    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        delegate?.userContentController(userContentController, didReceive: message)
    }
}

@MainActor
final class WebViewControllerBridge {
    weak var webView: WKWebView?
    private var pendingURL: URL?
    private var gateHost: String = "127.0.0.1"
    private var gateCookieName: String?
    private var gateToken: String?
    private var installedGateToken: String?

    var currentWebView: WKWebView? { webView }

    func configureLocalGateway(host: String, gateCookieName: String, gateToken: String) {
        self.gateHost = host
        self.gateCookieName = gateCookieName
        self.gateToken = gateToken
    }

    func attach(_ webView: WKWebView) {
        self.webView = webView
        if let pendingURL {
            self.pendingURL = nil
            load(url: pendingURL)
        }
    }

    func load(url: URL) {
        guard let webView else {
            pendingURL = url
            return
        }
        if url.host == gateHost {
            ensureGateCookieInstalled(on: webView) {
                webView.load(URLRequest(url: url, cachePolicy: .useProtocolCachePolicy))
            }
        } else {
            webView.load(URLRequest(url: url, cachePolicy: .useProtocolCachePolicy))
        }
    }

    func seedSessionCookie(_ value: String, forOrigin origin: String) async {
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              let comps = URLComponents(string: origin),
              let scheme = comps.scheme?.lowercased(),
              let host = comps.host, !host.isEmpty else {
            return
        }
        var props: [HTTPCookiePropertyKey: Any] = [
            .domain: host,
            .path: "/",
            .name: "agy_session",
            .value: trimmed,
            HTTPCookiePropertyKey("HttpOnly"): "TRUE",
        ]
        if scheme == "https" {
            props[.secure] = "TRUE"
        }
        guard let cookie = HTTPCookie(properties: props), let webView else { return }
        await withCheckedContinuation { (cont: CheckedContinuation<Void, Never>) in
            webView.configuration.websiteDataStore.httpCookieStore.setCookie(cookie) {
                cont.resume()
            }
        }
    }

    private func ensureGateCookieInstalled(on webView: WKWebView, force: Bool = false, completion: @escaping () -> Void) {
        guard let name = gateCookieName,
              let token = gateToken,
              !name.isEmpty,
              !token.isEmpty else {
            completion()
            return
        }
        if !force && installedGateToken == token {
            completion()
            return
        }
        let props: [HTTPCookiePropertyKey: Any] = [
            .domain: gateHost,
            .path: "/",
            .name: name,
            .value: token,
            .expires: Date(timeIntervalSinceNow: 7 * 24 * 3600),
            HTTPCookiePropertyKey("HttpOnly"): "TRUE",
        ]
        guard let cookie = HTTPCookie(properties: props) else {
            completion()
            return
        }
        webView.configuration.websiteDataStore.httpCookieStore.setCookie(cookie) { [weak self] in
            Task { @MainActor in
                self?.installedGateToken = token
                completion()
            }
        }
    }

    func reloadAfterProcessTermination() {
        guard let webView else { return }
        if webView.url?.host == gateHost {
            ensureGateCookieInstalled(on: webView, force: true) {
                webView.reload()
            }
        } else {
            webView.reload()
        }
    }

    /// Checks whether React failed to mount `#root` (blank screen with only Powertools ✨)
    /// and automatically reloads once the upstream ping confirms the server is healthy.
    func recoverIfBlankRoot() {
        guard let webView else { return }
        let script = """
        (function () {
          try {
            if (location.pathname.indexOf('/__agy/') === 0) return;
            var root = document.getElementById('root');
            if (!root || root.children.length > 0) return;
            var lastAt = parseInt(sessionStorage.getItem('agy_blank_root_reload_at') || '0', 10);
            if (Date.now() - lastAt < 12000) return;
            fetch('/__agy/api/powertools/ping', { cache: 'no-store' }).then(function(r) {
              if (!r || !r.ok) return;
              var cur = document.getElementById('root');
              if (cur && cur.children.length === 0) {
                sessionStorage.setItem('agy_blank_root_reload_at', String(Date.now()));
                window.location.reload();
              }
            }).catch(function() {});
          } catch (e) {}
        })();
        """
        Task {
            _ = try? await webView.evaluateJavaScript(script)
        }
    }

    /// Schedules delayed blank-`#root` self-heal checks after a loopback page finishes loading.
    func scheduleBlankRootCheck() {
        guard let webView else { return }
        let script = """
        (function () {
          try {
            if (location.pathname.indexOf('/__agy/') === 0) return;
            if (Array.isArray(window.__agyBlankRootTimers)) {
              for (var i = 0; i < window.__agyBlankRootTimers.length; i++) {
                clearTimeout(window.__agyBlankRootTimers[i]);
              }
            }
            function checkBlank() {
              try {
                if (location.pathname.indexOf('/__agy/') === 0) return;
                var root = document.getElementById('root');
                if (!root || root.children.length > 0) return;
                var lastAt = parseInt(sessionStorage.getItem('agy_blank_root_reload_at') || '0', 10);
                if (Date.now() - lastAt < 12000) return;
                fetch('/__agy/api/powertools/ping', { cache: 'no-store' }).then(function(r) {
                  if (!r || !r.ok) return;
                  var cur = document.getElementById('root');
                  if (cur && cur.children.length === 0) {
                    sessionStorage.setItem('agy_blank_root_reload_at', String(Date.now()));
                    window.location.reload();
                  }
                }).catch(function() {});
              } catch (e) {}
            }
            window.__agyBlankRootTimers = [
              setTimeout(checkBlank, 2500),
              setTimeout(checkBlank, 6000)
            ];
          } catch (e) {}
        })();
        """
        Task {
            _ = try? await webView.evaluateJavaScript(script)
        }
    }

    /// Navigates to a relative path (e.g. `/c/<id>`) inside the already-running
    /// Antigravity React SPA without tearing down WebSocket state, reloading the
    /// bundle, or stacking duplicate entries.
    func navigateInPlace(path: String, fallbackOrigin: String) async {
        let cleanPath = path.hasPrefix("/") ? path : "/"
        guard let webView else {
            if let url = URL(string: fallbackOrigin + cleanPath) {
                pendingURL = url
            }
            return
        }

        // Only do SPA in-place navigation when already loaded on the same origin and not on login.
        if let curURL = webView.url,
           let curScheme = curURL.scheme,
           let curHost = curURL.host,
           !curURL.path.hasPrefix("/__agy/") {
            var curOrigin = "\(curScheme)://\(curHost)"
            if let port = curURL.port {
                let isDefault = (curScheme == "http" && port == 80) || (curScheme == "https" && port == 443)
                if !isDefault { curOrigin += ":\(port)" }
            }
            if curOrigin.caseInsensitiveCompare(fallbackOrigin) == .orderedSame {
                let script = """
                const cur = (location.pathname || '/') + (location.search || '');
                if (cur === targetPath) return 'same';
                // Keep '/' behind '/c/...' so back always returns to home,
                // while replacing '/c/old' -> '/c/new' prevents stacked duplicates.
                const shouldReplace = (location.pathname || '/').startsWith('/c/');
                if (window.__agyRouter && typeof window.__agyRouter.navigate === 'function') {
                  try {
                    const m = targetPath.match(/^\\/c\\/([^/?#]+)$/);
                    if (m) {
                      await window.__agyRouter.navigate({
                        to: '/c/$cascadeId',
                        params: { cascadeId: decodeURIComponent(m[1]) },
                        replace: shouldReplace
                      });
                    } else {
                      await window.__agyRouter.navigate({ to: targetPath, replace: shouldReplace });
                    }
                    return 'router';
                  } catch (e) {}
                }
                return 'fallback';
                """
                let result = (try? await webView.callAsyncJavaScript(
                    script,
                    arguments: ["targetPath": cleanPath],
                    in: nil,
                    contentWorld: .page
                )) as? String
                if result == "same" || result == "router" {
                    return
                }
            }
        }

        if let url = URL(string: fallbackOrigin + cleanPath) {
            load(url: url)
        }
    }

    /// Performs an in-place SPA back navigation toward the home conversation list
    /// without WKWebView snapshot flashes, reloads, or ping-ponging back into a chat.
    /// Returns false (no-op) when already on the home conversation list.
    func navigateBackInPlace() async -> Bool {
        guard let webView else { return false }
        let script = """
        function isVisible(el) {
          if (!el) return false;
          const st = getComputedStyle(el);
          if (st.display === 'none' || st.visibility === 'hidden' || st.opacity === '0') return false;
          const r = el.getBoundingClientRect();
          return r.width > 0 && r.height > 0;
        }
        // 1. If a custom titlebar back button (e.g. plugin detail view) or mobile-back-to-home is visible, click it.
        const customBack = document.querySelector('[data-testid="titlebar-custom-back-button"]');
        if (isVisible(customBack)) {
          customBack.click();
          return true;
        }
        const homeBack = document.querySelector('[data-testid="mobile-back-to-home"]');
        if (isVisible(homeBack)) {
          homeBack.click();
          return true;
        }
        // 2. Otherwise check if we are already on the home conversation list.
        // Never call history.back() here — that can ping-pong back into /c/<id>.
        const curPath = location.pathname || '/';
        const sp = new URLSearchParams(location.search || '');
        const hasNewConvoScope = sp.has('project') || sp.has('section');
        if (curPath === '/' && !hasNewConvoScope) {
          return false;
        }
        if (window.__agyRouter && typeof window.__agyRouter.navigate === 'function') {
          try {
            await window.__agyRouter.navigate({ to: '/', search: () => ({}), replace: true });
            return true;
          } catch (e) {}
        }
        return false;
        """
        let didNav = (try? await webView.callAsyncJavaScript(
            script,
            arguments: [:],
            in: nil,
            contentWorld: .page
        )) as? Bool
        return didNav == true
    }

    func notifyNetworkRecovered() {
        guard let webView else { return }
        let script = """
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
        """
        Task {
            _ = try? await webView.evaluateJavaScript(script)
        }
    }

    func reload() {
        webView?.reload()
    }

    func currentPath() async -> String {
        guard let webView else { return "/" }
        do {
            let val = try await webView.evaluateJavaScript("(location.pathname || '/') + (location.search || '')")
            if let path = val as? String, path.hasPrefix("/"), !path.hasPrefix("//"), !path.hasPrefix("/__agy/") {
                return path
            }
        } catch {}
        return "/"
    }

    func handoff(to targetOrigin: String, overridePath: String? = nil) async {
        guard let webView else {
            if let url = URL(string: targetOrigin + (overridePath ?? "/")) {
                pendingURL = url
            }
            return
        }
        let nextPath: String
        if let overridePath, overridePath.hasPrefix("/") {
            nextPath = overridePath
        } else {
            nextPath = await currentPath()
        }

        let script = """
        const r = await fetch('/__agy/api/powertools/handoff', {
          method: 'POST',
          credentials: 'same-origin',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ next: nextPath })
        });
        if (!r.ok) return '';
        const d = await r.json();
        return (d && d.token) ? String(d.token) : '';
        """

        var token = ""
        do {
            let res = try await webView.callAsyncJavaScript(
                script,
                arguments: ["nextPath": nextPath],
                in: nil,
                contentWorld: .page
            )
            if let s = res as? String {
                token = s
            }
        } catch {}

        if !token.isEmpty {
            var comps = URLComponents(string: targetOrigin + "/__agy/handoff")
            comps?.queryItems = [
                URLQueryItem(name: "t", value: token),
                URLQueryItem(name: "next", value: nextPath),
            ]
            if let handoffURL = comps?.url {
                load(url: handoffURL)
                return
            }
        }
        if let directURL = URL(string: targetOrigin + nextPath) {
            load(url: directURL)
        }
    }

    func fetchDiscoveredRoutes() async -> [(url: String, kind: String)] {
        guard let webView else { return [] }
        let script = """
        const r = await fetch('/__agy/api/powertools/network', { credentials: 'same-origin' });
        if (!r.ok) return [];
        const d = await r.json();
        if (!d || !Array.isArray(d.endpoints)) return [];
        return d.endpoints
          .filter(e => e && e.url)
          .map(e => ({ url: String(e.url), kind: String(e.kind || '') }));
        """
        do {
            let res = try await webView.callAsyncJavaScript(script, arguments: [:], in: nil, contentWorld: .page)
            if let arr = res as? [[String: Any]] {
                return arr.compactMap { item in
                    guard let url = item["url"] as? String, !url.isEmpty else { return nil }
                    let kind = (item["kind"] as? String) ?? ""
                    return (url: url, kind: kind)
                }
            }
        } catch {}
        return []
    }

    func registerAPNS(token: String, sandbox: Bool, label: String) async -> (ok: Bool, configured: Bool, error: String?) {
        guard let webView else { return (false, false, nil) }
        let script = """
        const r = await fetch('/__agy/api/push/apns/register', {
          method: 'POST',
          credentials: 'same-origin',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ token, sandbox, label })
        });
        const d = await r.json().catch(() => ({}));
        return { ok: Boolean(r.ok && d.ok), configured: Boolean(d.apnsConfigured), error: d.error ? String(d.error) : '' };
        """
        do {
            let res = try await webView.callAsyncJavaScript(
                script,
                arguments: ["token": token, "sandbox": sandbox, "label": label],
                in: nil,
                contentWorld: .page
            )
            if let dict = res as? [String: Any] {
                let ok = (dict["ok"] as? Bool) ?? false
                let configured = (dict["configured"] as? Bool) ?? false
                let err = (dict["error"] as? String).flatMap { $0.isEmpty ? nil : $0 }
                return (ok, configured, err)
            }
        } catch {}
        return (false, false, nil)
    }

    func unregisterAPNS(token: String) async -> Bool {
        guard let webView, !token.isEmpty else { return false }
        let script = """
        const r = await fetch('/__agy/api/push/apns/unregister', {
          method: 'POST',
          credentials: 'same-origin',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ token })
        });
        return Boolean(r.ok);
        """
        do {
            let res = try await webView.callAsyncJavaScript(
                script,
                arguments: ["token": token],
                in: nil,
                contentWorld: .page
            )
            return (res as? Bool) ?? false
        } catch {
            return false
        }
    }

    func sendTestPush(token: String?) async -> (ok: Bool, message: String) {
        guard let webView else { return (false, "页面尚未加载完成") }
        let nextPath = await currentPath()
        let script = """
        const r = await fetch('/__agy/api/push/apns/test', {
          method: 'POST',
          credentials: 'same-origin',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ token: token || '', url: nextPath || '/' })
        });
        const d = await r.json().catch(() => ({}));
        return { ok: Boolean(r.ok && d.ok), error: d.error ? String(d.error) : '' };
        """
        do {
            let res = try await webView.callAsyncJavaScript(
                script,
                arguments: ["token": token ?? "", "nextPath": nextPath],
                in: nil,
                contentWorld: .page
            )
            if let dict = res as? [String: Any] {
                if (dict["ok"] as? Bool) == true {
                    return (true, "已发送测试通知，请留意顶部横幅")
                }
                if let err = dict["error"] as? String, !err.isEmpty {
                    return (false, err)
                }
            }
        } catch {}
        return (false, "发送失败，请确认已登录并配置好服务端推送密钥")
    }

    func syncNativeBridgeState(
        apnsEnabled: Bool,
        apnsReady: Bool,
        apnsHint: String?,
        activeOrigin: String? = nil,
        activeKind: String? = nil,
        activeLatencyMs: Int? = nil,
        offlineVersion: String? = nil
    ) {
        guard let webView else { return }
        let script = """
        if (window.__agyNativeApp && typeof window.__agyNativeApp._updateState === 'function') {
          var patch = { apnsEnabled, apnsReady, apnsHint: apnsHint || '' };
          if (activeOrigin !== '') patch.activeOrigin = activeOrigin;
          if (activeKind !== '') patch.activeKind = activeKind;
          if (activeLatencyMs >= 0) patch.activeLatencyMs = activeLatencyMs;
          if (offlineVersion !== '') patch.offlineVersion = offlineVersion;
          window.__agyNativeApp._updateState(patch);
        }
        """
        Task {
            _ = try? await webView.callAsyncJavaScript(
                script,
                arguments: [
                    "apnsEnabled": apnsEnabled,
                    "apnsReady": apnsReady,
                    "apnsHint": apnsHint ?? "",
                    "activeOrigin": activeOrigin ?? "",
                    "activeKind": activeKind ?? "",
                    "activeLatencyMs": activeLatencyMs ?? -1,
                    "offlineVersion": offlineVersion ?? "",
                ],
                in: nil,
                contentWorld: .page
            )
        }
    }

    func autoSubmitEnrollmentFormIfMatches(token: String) async {
        guard let webView, !token.isEmpty else { return }
        let script = """
        const form = document.querySelector('form[action="/__agy/login"]');
        const input = form && form.querySelector('input[name="t"]');
        if (form && input && input.value === expectedToken) {
          form.submit();
          return true;
        }
        return false;
        """
        _ = try? await webView.callAsyncJavaScript(
            script,
            arguments: ["expectedToken": token],
            in: nil,
            contentWorld: .page
        )
    }

    /// Smoothly scrolls the active visible Antigravity scroll container (chat,
    /// home list, settings, or open Enhance Hub sheet) back to the top.
    func scrollToTop() async -> Bool {
        guard let webView else { return false }
        let script = """
        function isVisible(el) {
          if (!el) return false;
          const st = getComputedStyle(el);
          if (st.display === 'none' || st.visibility === 'hidden' || st.opacity === '0') return false;
          const r = el.getBoundingClientRect();
          return r.width > 40 && r.height > 40;
        }
        function isScrollable(el) {
          if (!el || !isVisible(el)) return false;
          return el.scrollHeight > el.clientHeight + 4 && el.scrollTop > 1;
        }
        function findLargestScrollable(root) {
          let best = null;
          let bestArea = 0;
          const nodes = root.querySelectorAll('*');
          for (let i = 0; i < nodes.length; i++) {
            const el = nodes[i];
            if (!isScrollable(el)) continue;
            const r = el.getBoundingClientRect();
            const area = r.width * r.height;
            if (area > bestArea) {
              bestArea = area;
              best = el;
            }
          }
          return best;
        }

        // 1. If Enhance Hub sheet or a modal dialog is open and scrolled, scroll it first.
        const sheetBody = document.querySelector('#agy-pt-sheet .agy-pt-body');
        if (isScrollable(sheetBody)) {
          sheetBody.scrollTo({ top: 0, behavior: 'smooth' });
          return true;
        }
        const openDialog = document.querySelector('[role="dialog"]');
        if (openDialog && isVisible(openDialog)) {
          const dlgTarget = isScrollable(openDialog) ? openDialog : findLargestScrollable(openDialog);
          if (dlgTarget) {
            dlgTarget.scrollTo({ top: 0, behavior: 'smooth' });
            return true;
          }
        }

        // 2. Active conversation view or home conversation list.
        const prioritySelectors = [
          '[data-testid="conversation-view"]',
          '[data-sidebar-scroll-container="true"]'
        ];
        for (const sel of prioritySelectors) {
          const el = document.querySelector(sel);
          if (!el || !isVisible(el)) continue;
          if (isScrollable(el)) {
            el.scrollTo({ top: 0, behavior: 'smooth' });
            return true;
          }
          const child = findLargestScrollable(el);
          if (child) {
            child.scrollTo({ top: 0, behavior: 'smooth' });
            return true;
          }
        }

        // 3. Largest visible scrolled container on screen, or document root.
        const any = findLargestScrollable(document);
        if (any) {
          any.scrollTo({ top: 0, behavior: 'smooth' });
          return true;
        }
        if ((window.scrollY || document.documentElement.scrollTop || 0) > 2) {
          window.scrollTo({ top: 0, behavior: 'smooth' });
          return true;
        }
        return false;
        """
        let scrolled = (try? await webView.callAsyncJavaScript(
            script,
            arguments: [:],
            in: nil,
            contentWorld: .page
        )) as? Bool
        return scrolled == true
    }
}

/// Hosts WKWebView and continuously disables `scrollsToTop` on WKWebView's
/// internal scroll views so the dedicated top safe-area StatusBarScrollCatcher
/// remains the sole status-bar scroll-to-top responder in the window.
final class WebViewHostView: UIView {
    let webView: WKWebView

    init(webView: WKWebView) {
        self.webView = webView
        super.init(frame: .zero)
        backgroundColor = .clear
        addSubview(webView)
        disableCompetingScrollsToTop()
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        webView.frame = bounds
        disableCompetingScrollsToTop()
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        disableCompetingScrollsToTop()
        return super.hitTest(point, with: event)
    }

    func disableCompetingScrollsToTop() {
        Self.clearScrollsToTop(in: webView)
    }

    private static func clearScrollsToTop(in view: UIView) {
        if let sv = view as? UIScrollView, sv.scrollsToTop {
            sv.scrollsToTop = false
        }
        for sub in view.subviews {
            clearScrollsToTop(in: sub)
        }
    }
}

/// Transparent UIScrollView placed strictly inside the top status-bar safe area
/// (`isUserInteractionEnabled = true`, `scrollsToTop = true`, `contentOffset.y > 0`)
/// so tapping the iOS status bar (clock / battery / sides of Dynamic Island)
/// reliably triggers `scrollViewShouldScrollToTop` without blocking web content.
struct StatusBarScrollCatcher: UIViewRepresentable {
    let onTap: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(onTap: onTap)
    }

    func makeUIView(context: Context) -> UIScrollView {
        let sv = CatcherScrollView(frame: .zero)
        sv.backgroundColor = .clear
        sv.isUserInteractionEnabled = true
        sv.isScrollEnabled = true
        sv.scrollsToTop = true
        sv.showsVerticalScrollIndicator = false
        sv.showsHorizontalScrollIndicator = false
        sv.contentInsetAdjustmentBehavior = .never
        sv.panGestureRecognizer.isEnabled = false
        sv.pinchGestureRecognizer?.isEnabled = false
        sv.delegate = context.coordinator

        let tap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleDirectTap))
        sv.addGestureRecognizer(tap)
        return sv
    }

    func updateUIView(_ uiView: UIScrollView, context: Context) {
        context.coordinator.onTap = onTap
    }

    private final class CatcherScrollView: UIScrollView {
        override func layoutSubviews() {
            super.layoutSubviews()
            let w = max(bounds.width, 1)
            let h = max(bounds.height, 44)
            contentSize = CGSize(width: w, height: h + 200)
            if contentOffset.y < 10 {
                contentOffset = CGPoint(x: 0, y: 40)
            }
        }
    }

    final class Coordinator: NSObject, UIScrollViewDelegate {
        var onTap: () -> Void
        private var lastFiredAt: CFAbsoluteTime = 0

        init(onTap: @escaping () -> Void) {
            self.onTap = onTap
        }

        private func fireDebounced() {
            let now = CFAbsoluteTimeGetCurrent()
            guard now - lastFiredAt > 0.25 else { return }
            lastFiredAt = now
            onTap()
        }

        func scrollViewShouldScrollToTop(_ scrollView: UIScrollView) -> Bool {
            fireDebounced()
            // Return false so contentOffset.y stays > 0 for every future status-bar tap.
            return false
        }

        @objc func handleDirectTap() {
            fireDebounced()
        }
    }
}

struct WebViewContainer: UIViewRepresentable {
    @ObservedObject var viewModel: AppViewModel

    func makeCoordinator() -> Coordinator {
        Coordinator(viewModel: viewModel)
    }

    func makeUIView(context: Context) -> WebViewHostView {
        let contentController = WKUserContentController()
        let bridgeScript = WKUserScript(
            source: Self.nativeBridgeJS,
            injectionTime: .atDocumentStart,
            forMainFrameOnly: true
        )
        contentController.addUserScript(bridgeScript)
        contentController.add(WeakScriptMessageHandler(context.coordinator), name: "agyNative")

        let cfg = WKWebViewConfiguration()
        cfg.websiteDataStore = .default()
        cfg.userContentController = contentController
        cfg.allowsInlineMediaPlayback = true
        cfg.defaultWebpagePreferences.allowsContentJavaScript = true

        let webView = WKWebView(frame: .zero, configuration: cfg)
        let adaptiveBg = UIColor { trait in
            if trait.userInterfaceStyle == .dark {
                return UIColor(red: 11 / 255.0, green: 11 / 255.0, blue: 14 / 255.0, alpha: 1)
            }
            return .systemBackground
        }
        webView.overrideUserInterfaceStyle = .unspecified
        webView.isOpaque = false
        webView.backgroundColor = adaptiveBg
        webView.scrollView.backgroundColor = adaptiveBg
        webView.scrollView.scrollsToTop = false
        webView.underPageBackgroundColor = adaptiveBg
        // Use a custom left-edge swipe gesture routed to Antigravity's SPA back
        // button instead of WKWebView's native browser back-stack gesture, which
        // flashes stale screenshots and reloads the SPA across cross-document loads.
        webView.allowsBackForwardNavigationGestures = false
        let edgeSwipe = UIScreenEdgePanGestureRecognizer(
            target: context.coordinator,
            action: #selector(Coordinator.handleLeftEdgeSwipe(_:))
        )
        edgeSwipe.edges = .left
        edgeSwipe.delegate = context.coordinator
        edgeSwipe.cancelsTouchesInView = false
        webView.addGestureRecognizer(edgeSwipe)
        webView.navigationDelegate = context.coordinator
        webView.uiDelegate = context.coordinator

        let host = WebViewHostView(webView: webView)
        context.coordinator.hostView = host
        viewModel.bridge.attach(webView)
        return host
    }

    func updateUIView(_ uiView: WebViewHostView, context: Context) {}

    private static let nativeBridgeJS = """
    (function () {
      if (window.__agyNativeApp && window.__agyNativeApp.isNative) return;
      var _state = { apnsEnabled: true, apnsReady: false, apnsHint: "", activeOrigin: "", activeKind: "", activeLatencyMs: null, offlineVersion: "" };
      function post(payload) {
        try {
          if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) {
            window.webkit.messageHandlers.agyNative.postMessage(payload);
          }
        } catch (e) {}
      }
      window.__agyNativeApp = {
        isNative: true,
        platform: "ios",
        copyText: function (text) {
          post({ action: "copyText", text: String(text == null ? "" : text) });
        },
        openSettings: function () {
          post({ action: "openSettings" });
        },
        sendTestPush: function () {
          post({ action: "sendTestPush" });
        },
        setPushEnabled: function (enabled) {
          post({ action: "setPushEnabled", enabled: Boolean(enabled) });
        },
        switchRoute: function (origin) {
          post({ action: "switchRoute", origin: String(origin || "") });
        },
        getState: function () {
          return Object.assign({}, _state);
        },
        _updateState: function (patch) {
          if (patch && typeof patch === "object") {
            _state = Object.assign({}, _state, patch);
            try { window.dispatchEvent(new CustomEvent("agy-native-state-change", { detail: _state })); } catch (e) {}
          }
        }
      };
    })();
    """

    @MainActor
    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, UIGestureRecognizerDelegate {
        private let viewModel: AppViewModel
        weak var hostView: WebViewHostView?
        private var edgeSwipeTriggered = false

        init(viewModel: AppViewModel) {
            self.viewModel = viewModel
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            true
        }

        @objc func handleLeftEdgeSwipe(_ gr: UIScreenEdgePanGestureRecognizer) {
            guard let view = gr.view else { return }
            switch gr.state {
            case .began:
                edgeSwipeTriggered = false
            case .changed:
                let tx = gr.translation(in: view).x
                let ty = abs(gr.translation(in: view).y)
                if !edgeSwipeTriggered && tx > 72 && tx > ty * 1.5 {
                    edgeSwipeTriggered = true
                    triggerSPABack()
                }
            case .ended:
                let tx = gr.translation(in: view).x
                let vx = gr.velocity(in: view).x
                if !edgeSwipeTriggered && (tx > 55 || (tx > 25 && vx > 450)) {
                    edgeSwipeTriggered = true
                    triggerSPABack()
                }
                edgeSwipeTriggered = false
            default:
                edgeSwipeTriggered = false
            }
        }

        private func triggerSPABack() {
            Task { @MainActor in
                let didGoBack = await viewModel.bridge.navigateBackInPlace()
                if didGoBack {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
            }
        }

        func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.name == "agyNative",
                  let body = message.body as? [String: Any],
                  let action = body["action"] as? String else { return }

            Task { @MainActor in
                switch action {
                case "copyText":
                    if let text = body["text"] as? String {
                        UIPasteboard.general.string = text
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                case "openSettings":
                    viewModel.showSettingsSheet = true
                case "sendTestPush":
                    viewModel.sendTestPush()
                case "setPushEnabled":
                    let enabled = (body["enabled"] as? Bool) ?? true
                    viewModel.setPushEnabled(enabled)
                case "switchRoute":
                    if let origin = body["origin"] as? String {
                        let kind = viewModel.config.routeKind(for: origin)
                        await viewModel.switchToRoute(origin, kind: kind, latencyMs: nil, currentReachable: true, showToast: true)
                    }
                default:
                    break
                }
            }
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            hostView?.disableCompetingScrollsToTop()
            let url = webView.url
            Task { @MainActor in
                viewModel.onPageLoaded(url: url)
            }
        }

        func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            let nsErr = error as NSError
            if nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled { return }
            let url = webView.url
            Task { @MainActor in
                viewModel.onPageLoadFailed(url: url)
            }
        }

        func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
            let nsErr = error as NSError
            if nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled { return }
            let url = webView.url
            Task { @MainActor in
                viewModel.onPageLoadFailed(url: url)
            }
        }

        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
            // Ensure the local loopback listener AND upstream route are ready before
            // reloading after iOS reclaims WebContent during multi-hour background sleep.
            Task { @MainActor in
                guard viewModel.config.offlineModeEnabled else {
                    webView.reload()
                    return
                }
                let oldPort = viewModel.gateway.port
                _ = await viewModel.ensureGatewayStartedAndRecoverIfNeeded(forceProbe: true)
                if viewModel.gateway.activeUpstream == nil {
                    if !viewModel.isRouting {
                        await viewModel.evaluateAndConnect(forceSwitch: false, showToastOnSwitch: false)
                    } else {
                        _ = await viewModel.gateway.waitForUpstream(timeout: 2.5)
                    }
                }
                if viewModel.gateway.port == oldPort {
                    viewModel.bridge.reloadAfterProcessTermination()
                }
            }
        }

        func webView(
            _ webView: WKWebView,
            requestMediaCapturePermissionFor origin: WKSecurityOrigin,
            initiatedByFrame frame: WKFrameInfo,
            type: WKMediaCaptureType,
            decisionHandler: @escaping @MainActor (WKPermissionDecision) -> Void
        ) {
            let host = origin.host.lowercased()
            var allowedHosts: Set<String> = ["127.0.0.1", "localhost"]
            for entry in viewModel.config.allOrigins {
                if let h = URLComponents(string: entry.origin)?.host?.lowercased() {
                    allowedHosts.insert(h)
                }
            }
            if let active = viewModel.activeOrigin, let ah = URLComponents(string: active)?.host?.lowercased() {
                allowedHosts.insert(ah)
            }
            decisionHandler(allowedHosts.contains(host) ? .grant : .prompt)
        }

        func webView(
            _ webView: WKWebView,
            createWebViewWith configuration: WKWebViewConfiguration,
            for navigationAction: WKNavigationAction,
            windowFeatures: WKWindowFeatures
        ) -> WKWebView? {
            if navigationAction.targetFrame == nil, let url = navigationAction.request.url {
                if let scheme = url.scheme?.lowercased(), scheme == "http" || scheme == "https" {
                    let host = url.host?.lowercased() ?? ""
                    if host != "127.0.0.1" && host != "localhost" {
                        UIApplication.shared.open(url)
                    }
                }
            }
            return nil
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptAlertPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo,
            completionHandler: @escaping @MainActor () -> Void
        ) {
            guard let top = Self.topViewController() else {
                completionHandler()
                return
            }
            let alert = UIAlertController(title: nil, message: message, preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "好", style: .default) { _ in completionHandler() })
            top.present(alert, animated: true)
        }

        func webView(
            _ webView: WKWebView,
            runJavaScriptConfirmPanelWithMessage message: String,
            initiatedByFrame frame: WKFrameInfo,
            completionHandler: @escaping @MainActor (Bool) -> Void
        ) {
            guard let top = Self.topViewController() else {
                completionHandler(false)
                return
            }
            let alert = UIAlertController(title: nil, message: message, preferredStyle: .alert)
            alert.addAction(UIAlertAction(title: "取消", style: .cancel) { _ in completionHandler(false) })
            alert.addAction(UIAlertAction(title: "确定", style: .default) { _ in completionHandler(true) })
            top.present(alert, animated: true)
        }

        private static func topViewController() -> UIViewController? {
            let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
            let keyWindow = scenes.flatMap(\.windows).first(where: \.isKeyWindow)
            var top = keyWindow?.rootViewController
            while let presented = top?.presentedViewController {
                top = presented
            }
            return top
        }
    }
}
