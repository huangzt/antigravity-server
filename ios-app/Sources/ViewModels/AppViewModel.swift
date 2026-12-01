import Combine
import SwiftUI
import UIKit

@MainActor
final class AppViewModel: ObservableObject {
    @Published var config: ServerConfig
    @Published var activeOrigin: String?
    @Published var activeKind: RouteKind = .publicDomain
    @Published var activeLatencyMs: Int?
    @Published var probeResults: [RouteProbeResult] = []
    @Published var isRouting: Bool = false
    @Published var isOffline: Bool = false
    @Published var showSettingsSheet: Bool = false
    @Published var toastMessage: String?

    let bridge = WebViewControllerBridge()
    private var cancellables = Set<AnyCancellable>()
    private var lastRouteCheckAt: Date = .distantPast
    private var toastTask: Task<Void, Never>?
    private var pendingAutoEnrollToken: String?

    init() {
        self.config = ServerConfig.load()
        setupObservers()
    }

    private func setupObservers() {
        PushCoordinator.shared.$deviceTokenHex
            .compactMap { $0 }
            .sink { [weak self] _ in
                Task { @MainActor in
                    await self?.registerAPNSIfPossible()
                }
            }
            .store(in: &cancellables)

        PushCoordinator.shared.$pendingDeepLinkPath
            .compactMap { $0 }
            .sink { [weak self] _ in
                Task { @MainActor in
                    self?.openPendingDeepLinkIfPossible()
                }
            }
            .store(in: &cancellables)
    }

    func saveInitialSetup(publicRaw: String, lanRaw: String) {
        var next = config
        if let pub = ServerConfig.normalizeOrigin(publicRaw) {
            next.publicURL = pub
        }
        if let lan = ServerConfig.normalizeOrigin(lanRaw) {
            next.lanURLs = [lan]
        }
        next.preferLAN = true
        config = next
        config.save()
        Task {
            await evaluateAndConnect(forceSwitch: true, showToastOnSwitch: false)
        }
    }

    @discardableResult
    func handleScannedQR(_ raw: String) -> String? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let comps = URLComponents(string: trimmed),
              let origin = ServerConfig.normalizeOrigin(trimmed) else {
            return "二维码内容不是有效的服务器地址"
        }

        let isLAN = ServerConfig.isLANOrigin(origin)
        var next = config
        if isLAN {
            if !next.lanURLs.contains(origin) {
                next.lanURLs.insert(origin, at: 0)
            }
        } else {
            next.publicURL = origin
        }
        next.preferLAN = true
        next.lastActiveOrigin = origin
        config = next
        config.save()

        activeOrigin = origin
        activeKind = isLAN ? .lan : .publicDomain
        activeLatencyMs = nil
        isOffline = false
        showSettingsSheet = false
        lastRouteCheckAt = Date()

        let token = comps.queryItems?.first(where: { $0.name == "t" })?.value?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if comps.path == "/__agy/login", !token.isEmpty, let fullURL = comps.url {
            pendingAutoEnrollToken = token
            bridge.load(url: fullURL)
            showToast("扫码成功，正在自动登录…")
            return nil
        }

        pendingAutoEnrollToken = nil
        if let url = URL(string: origin + "/") {
            bridge.load(url: url)
        }
        showToast("已自动配置服务器地址")
        return nil
    }

    func onSceneBecomeActive() {
        PushCoordinator.shared.clearBadge()
        PushCoordinator.shared.refreshAuthorizationStatus()
        LiveActivityManager.shared.reconcileExistingActivities()
        guard config.hasAnyRoute else { return }
        Task {
            await LiveActivityManager.shared.syncActiveActivitiesFromServer(force: false)
        }

        // If a push notification was just tapped while already connected, jump in-place immediately
        // without waiting for network probing or triggering a full page reload.
        if activeOrigin != nil && !isOffline {
            openPendingDeepLinkIfPossible()
            if Date().timeIntervalSince(lastRouteCheckAt) < 12.0 {
                return
            }
        }
        Task {
            await evaluateAndConnect(forceSwitch: false, showToastOnSwitch: true)
        }
    }

    func evaluateAndConnect(forceSwitch: Bool, showToastOnSwitch: Bool) async {
        guard config.hasAnyRoute else { return }
        guard !isRouting else { return }
        isRouting = true
        lastRouteCheckAt = Date()
        defer { isRouting = false }

        let (best, all) = await NetworkRouter.findBestRoute(config: config)
        probeResults = all

        guard let target = best else {
            if activeOrigin == nil {
                isOffline = true
            } else {
                showToast("当前网络暂不可达，请检查 Wi-Fi 或蜂窝网络")
            }
            return
        }

        isOffline = false
        let current = activeOrigin

        if current == nil {
            let deepLink = PushCoordinator.shared.consumeDeepLinkPath() ?? "/"
            dismissEndedLiveActivityIfConversation(deepLink)
            activeOrigin = target.origin
            activeKind = target.kind
            activeLatencyMs = target.latencyMs
            config.lastActiveOrigin = target.origin
            config.save()
            if let url = URL(string: target.origin + deepLink) {
                bridge.load(url: url)
            }
            if showToastOnSwitch, let ms = target.latencyMs {
                showToast("已连接\(target.kind.displayName) · \(ms)ms")
            }
            return
        }

        if current == target.origin {
            activeKind = target.kind
            activeLatencyMs = target.latencyMs
            openPendingDeepLinkIfPossible()
            return
        }

        // Check whether current origin is still reachable before switching
        let currentStillAlive = all.first(where: { $0.origin == current })?.reachable ?? false
        let upgradingToHTTPSLAN = target.kind == .lan
            && target.origin.lowercased().hasPrefix("https://")
            && !(current?.lowercased().hasPrefix("https://") ?? false)
        let shouldSwitch: Bool
        if forceSwitch || !currentStillAlive {
            shouldSwitch = true
        } else if config.preferLAN && target.kind == .lan && (activeKind == .publicDomain || upgradingToHTTPSLAN) {
            shouldSwitch = true
        } else {
            shouldSwitch = false
        }

        if shouldSwitch {
            await switchToRoute(target.origin, kind: target.kind, latencyMs: target.latencyMs, currentReachable: currentStillAlive, showToast: showToastOnSwitch)
        } else {
            openPendingDeepLinkIfPossible()
        }
    }

    func switchToRoute(_ targetOrigin: String, kind: RouteKind, latencyMs: Int?, currentReachable: Bool, showToast shouldToast: Bool) async {
        guard let norm = ServerConfig.normalizeOrigin(targetOrigin) else { return }
        let deepLink = PushCoordinator.shared.consumeDeepLinkPath()
        if let deepLink {
            dismissEndedLiveActivityIfConversation(deepLink)
        }

        activeOrigin = norm
        activeKind = kind
        activeLatencyMs = latencyMs
        isOffline = false
        config.lastActiveOrigin = norm
        config.save()

        if currentReachable {
            await bridge.handoff(to: norm, overridePath: deepLink)
        } else {
            let path: String
            if let deepLink {
                path = deepLink
            } else {
                path = await bridge.currentPath()
            }
            if let url = URL(string: norm + path) {
                bridge.load(url: url)
            }
        }

        if shouldToast {
            if let ms = latencyMs {
                showToast("已切换至\(kind.displayName) · \(ms)ms")
            } else {
                showToast("已切换至\(kind.displayName)")
            }
        }
    }

    func onSceneWillBackground() {
        guard config.hasAnyRoute && config.liveActivityEnabled else { return }
        Task {
            await LiveActivityManager.shared.syncSessionCookies(from: bridge.currentWebView, activeOrigin: activeOrigin)
            await LiveActivityManager.shared.syncActiveActivitiesFromServer(force: true)
        }
    }

    func onPageLoaded(url: URL?) {
        guard let url, let scheme = url.scheme, let host = url.host else { return }
        var origin = "\(scheme)://\(host)"
        if let port = url.port {
            let isDefault = (scheme == "http" && port == 80) || (scheme == "https" && port == 443)
            if !isDefault { origin += ":\(port)" }
        }
        activeOrigin = origin
        activeKind = config.routeKind(for: origin)
        isOffline = false

        // Skip post-auth sync while on login page; clear stale saved session cookie if redirected to login
        if url.path.hasPrefix("/__agy/login") {
            LiveActivityManager.shared.clearSavedSession()
            if let tok = pendingAutoEnrollToken {
                pendingAutoEnrollToken = nil
                Task {
                    await bridge.autoSubmitEnrollmentFormIfMatches(token: tok)
                }
            }
            return
        }

        Task {
            await LiveActivityManager.shared.syncSessionCookies(from: bridge.currentWebView, activeOrigin: origin)
            await syncDiscoveredLANRoutes()
            await registerAPNSIfPossible()
            await syncLiveActivityTokensIfPossible()
            await LiveActivityManager.shared.syncActiveActivitiesFromServer(force: false)
            openPendingDeepLinkIfPossible()
        }
    }

    func onPageLoadFailed(url: URL?) {
        // If current route failed (for example, walked out of Wi-Fi while on LAN), failover immediately
        guard config.hasAnyRoute else { return }
        Task {
            await evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
        }
    }

    func openPendingDeepLinkIfPossible() {
        guard let origin = activeOrigin,
              let path = PushCoordinator.shared.consumeDeepLinkPath() else { return }
        dismissEndedLiveActivityIfConversation(path)
        Task {
            await bridge.navigateInPlace(path: path, fallbackOrigin: origin)
        }
    }

    private func dismissEndedLiveActivityIfConversation(_ path: String) {
        guard path.hasPrefix("/c/") else { return }
        let cid = String(path.dropFirst(3)).split(separator: "/").first.map(String.init) ?? ""
        if !cid.isEmpty {
            LiveActivityManager.shared.dismissEndedActivity(for: cid)
        }
    }

    private func syncDiscoveredLANRoutes() async {
        let discovered = await bridge.fetchDiscoveredRoutes()
        guard !discovered.isEmpty else { return }
        var updated = config
        var changed = false
        for item in discovered {
            guard let norm = ServerConfig.normalizeOrigin(item.url) else { continue }
            let isLAN = item.kind == "lan" || item.kind == "vpn" || ServerConfig.isLANOrigin(norm)
            if isLAN {
                if !updated.lanURLs.contains(norm) {
                    if norm.lowercased().hasPrefix("https://") {
                        updated.lanURLs.insert(norm, at: 0)
                    } else {
                        updated.lanURLs.append(norm)
                    }
                    changed = true
                }
            } else if updated.publicURL.isEmpty {
                updated.publicURL = norm
                changed = true
            }
        }
        if changed {
            config = updated
            config.save()
        }
    }

    func registerAPNSIfPossible() async {
        guard activeOrigin != nil else { return }
        if !config.pushEnabled {
            bridge.syncNativeBridgeState(apnsEnabled: false, apnsReady: false, apnsHint: nil)
            return
        }
        guard let token = PushCoordinator.shared.deviceTokenHex else {
            let hint: String
            if PushCoordinator.shared.authorizationStatus == .denied {
                hint = "请在 iPhone「设置 → 通知 → Antigravity」中开启允许通知。"
            } else {
                hint = "正在向系统申请推送权限，真机签名运行后会自动激活。"
            }
            bridge.syncNativeBridgeState(apnsEnabled: true, apnsReady: false, apnsHint: hint)
            return
        }
        let res = await bridge.registerAPNS(
            token: token,
            sandbox: PushCoordinator.shared.isSandbox,
            label: UIDevice.current.name
        )
        if res.ok {
            PushCoordinator.shared.serverAPNSConfigured = res.configured
            if res.configured {
                bridge.syncNativeBridgeState(apnsEnabled: true, apnsReady: true, apnsHint: nil)
            } else {
                bridge.syncNativeBridgeState(
                    apnsEnabled: true,
                    apnsReady: false,
                    apnsHint: "设备已登记，请在 Mac 端配置 ~/.agy-remote/apns.json 后重启 agy-server 即可开启原生推送。"
                )
            }
        }
    }

    func setPushEnabled(_ enabled: Bool) {
        var next = config
        next.pushEnabled = enabled
        config = next
        config.save()

        Task {
            if enabled {
                PushCoordinator.shared.requestPermissionAndRegister()
                await registerAPNSIfPossible()
                showToast("已开启本机推送通知")
            } else {
                if let token = PushCoordinator.shared.deviceTokenHex {
                    _ = await bridge.unregisterAPNS(token: token)
                }
                bridge.syncNativeBridgeState(apnsEnabled: false, apnsReady: false, apnsHint: nil)
                showToast("已关闭本机推送通知")
            }
        }
    }

    func sendTestPush() {
        guard config.pushEnabled else {
            showToast("推送通知当前已关闭，请先开启")
            return
        }
        Task {
            let res = await bridge.sendTestPush(token: PushCoordinator.shared.deviceTokenHex)
            showToast(res.message)
        }
    }

    func handleIncomingURL(_ url: URL) {
        guard url.scheme?.lowercased() == "antigravity" else { return }
        let host = (url.host ?? "").lowercased()
        let parts = url.pathComponents.filter { $0 != "/" && !$0.isEmpty }
        var targetPath: String?
        if (host == "c" || host == "cascade"), let cid = parts.first, !cid.isEmpty {
            LiveActivityManager.shared.dismissEndedActivity(for: cid)
            targetPath = "/c/\(cid)"
        } else if host == "home" {
            targetPath = "/"
        }
        guard let targetPath else { return }
        PushCoordinator.shared.pendingDeepLinkPath = targetPath
        openPendingDeepLinkIfPossible()
    }

    func syncLiveActivityTokensIfPossible() async {
        await LiveActivityManager.shared.syncAllTokensToServer()
    }

    func setLiveActivityEnabled(_ enabled: Bool) {
        var next = config
        next.liveActivityEnabled = enabled
        config = next
        config.save()

        Task {
            let la = LiveActivityManager.shared
            if enabled {
                la.startObserving()
                await la.syncSessionCookies(from: bridge.currentWebView, activeOrigin: activeOrigin)
                await la.syncAllTokensToServer()
                showToast("已开启灵动岛与锁屏实时状态")
            } else {
                la.endAllActivities()
                await la.reportDisableDevice()
                showToast("已关闭灵动岛与锁屏实时状态")
            }
        }
    }

    func sendTestLiveActivity() async {
        guard config.liveActivityEnabled else {
            showToast("请先开启灵动岛与锁屏实时状态")
            return
        }
        await LiveActivityManager.shared.syncSessionCookies(from: bridge.currentWebView, activeOrigin: activeOrigin)
        let res = await LiveActivityManager.shared.sendTestLiveActivityNative()
        showToast(res.message)
    }

    func updatePublicURL(_ raw: String) {
        var next = config
        next.publicURL = ServerConfig.normalizeOrigin(raw) ?? ""
        config = next
        config.save()
    }

    func addLANURL(_ raw: String) -> Bool {
        guard let norm = ServerConfig.normalizeOrigin(raw) else { return false }
        var next = config
        if !next.lanURLs.contains(norm) {
            next.lanURLs.append(norm)
            config = next
            config.save()
        }
        return true
    }

    func removeLANURL(_ origin: String) {
        var next = config
        next.lanURLs.removeAll { $0 == origin }
        config = next
        config.save()
    }

    func setPreferLAN(_ prefer: Bool) {
        var next = config
        next.preferLAN = prefer
        config = next
        config.save()
    }

    func showToast(_ message: String) {
        toastTask?.cancel()
        withAnimation(.easeOut(duration: 0.2)) {
            toastMessage = message
        }
        toastTask = Task {
            try? await Task.sleep(nanoseconds: 2_600_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.easeIn(duration: 0.2)) {
                    self.toastMessage = nil
                }
            }
        }
    }
}
