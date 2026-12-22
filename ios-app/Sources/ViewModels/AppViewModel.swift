import Combine
import SwiftUI
import UIKit
import WebKit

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
    @Published var offlineBundleVersion: String?
    @Published var offlineBundleSizeBytes: Int64 = 0
    @Published var pendingUpdateVersion: String?
    @Published var isCheckingBundleUpdate: Bool = false
    @Published var showLaunchOverlay: Bool = false
    @Published var isReconnectingAfterWeakNet: Bool = false
    @Published var savedThemeBgHex: String?
    @Published var savedThemeIsDark: Bool?

    let bridge = WebViewControllerBridge()
    let bundleStore = OfflineBundleStore()
    lazy var gateway = LocalGateway(bundleStore: bundleStore)
    private let pathWatcher = NetworkPathWatcher()
    private var cancellables = Set<AnyCancellable>()
    private var lastRouteCheckAt: Date = .distantPast
    private var lastBundleCheckAt: Date = .distantPast
    private var hasStartedInitialBoot = false
    private var hasLoadedInitialPage = false
    private var gatewayReady = false
    private var lastBoundGatewayPort: UInt16 = 0
    private var isInForeground = true
    private var lastPathSatisfied = true
    private var enteredBackgroundAt: Date?
    private var needsReconnectRecovery = false
    private var shouldResetConnectionsOnRecovery = false
    private var reconnectRetryTask: Task<Void, Never>?
    private var launchOverlayTimeoutTask: Task<Void, Never>?
    private var lastAPNSReady = false
    private var lastAPNSHint: String?
    private var dismissedPendingVersion: String?
    private var toastTask: Task<Void, Never>?
    private var pendingAutoEnrollToken: String?

    private static let themeBgHexKey = "agy_last_theme_bg_hex_v1"
    private static let themeIsDarkKey = "agy_last_theme_is_dark_v1"

    init() {
        let loaded = ServerConfig.load()
        self.config = loaded
        self.showLaunchOverlay = loaded.hasAnyRoute
        self.savedThemeBgHex = UserDefaults.standard.string(forKey: Self.themeBgHexKey)
        if UserDefaults.standard.object(forKey: Self.themeIsDarkKey) != nil {
            self.savedThemeIsDark = UserDefaults.standard.bool(forKey: Self.themeIsDarkKey)
        }
        refreshOfflineCacheStats()
        setupObservers()
        setupGatewayCallbacks()
        pathWatcher.start()
        if self.showLaunchOverlay {
            scheduleLaunchOverlayTimeout()
        }
        Task {
            await ensureGatewayStartedAndRecoverIfNeeded()
        }
    }

    var launchBackgroundUIColor: UIColor {
        if let hex = savedThemeBgHex, let parsed = Self.color(fromHex: hex) {
            return parsed
        }
        if let isDark = savedThemeIsDark {
            return isDark ? UIColor(red: 11 / 255.0, green: 11 / 255.0, blue: 14 / 255.0, alpha: 1) : .white
        }
        return UIColor { trait in
            trait.userInterfaceStyle == .dark
                ? UIColor(red: 11 / 255.0, green: 11 / 255.0, blue: 14 / 255.0, alpha: 1)
                : .systemBackground
        }
    }

    var launchBackgroundColor: Color {
        Color(uiColor: launchBackgroundUIColor)
    }

    var launchIsDark: Bool {
        if let isDark = savedThemeIsDark {
            return isDark
        }
        return UITraitCollection.current.userInterfaceStyle == .dark
    }

    func updateSavedTheme(bgHex: String?, isDark: Bool?) {
        var changed = false
        if let hex = bgHex?.trimmingCharacters(in: .whitespacesAndNewlines),
           Self.color(fromHex: hex) != nil,
           hex.caseInsensitiveCompare(savedThemeBgHex ?? "") != .orderedSame {
            savedThemeBgHex = hex
            UserDefaults.standard.set(hex, forKey: Self.themeBgHexKey)
            changed = true
        }
        if let isDark, savedThemeIsDark != isDark {
            savedThemeIsDark = isDark
            UserDefaults.standard.set(isDark, forKey: Self.themeIsDarkKey)
            changed = true
        }
        if changed {
            bridge.applyBackgroundColor(launchBackgroundUIColor)
        }
    }

    func markWebAppReady(bgHex: String?, isDark: Bool?) {
        updateSavedTheme(bgHex: bgHex, isDark: isDark)
        dismissLaunchOverlay()
    }

    func onWebContentTerminated() {
        showLaunchOverlay = true
        scheduleLaunchOverlayTimeout()
    }

    private func scheduleLaunchOverlayTimeout() {
        launchOverlayTimeoutTask?.cancel()
        launchOverlayTimeoutTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 2_800_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                self?.dismissLaunchOverlay()
            }
        }
    }

    private func dismissLaunchOverlay() {
        launchOverlayTimeoutTask?.cancel()
        launchOverlayTimeoutTask = nil
        guard showLaunchOverlay else { return }
        withAnimation(.easeOut(duration: 0.22)) {
            showLaunchOverlay = false
        }
    }

    private static func color(fromHex raw: String) -> UIColor? {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if s.hasPrefix("#") { s.removeFirst() }
        guard s.count == 6, let val = UInt32(s, radix: 16) else { return nil }
        let r = CGFloat((val >> 16) & 0xFF) / 255.0
        let g = CGFloat((val >> 8) & 0xFF) / 255.0
        let b = CGFloat(val & 0xFF) / 255.0
        return UIColor(red: r, green: g, blue: b, alpha: 1)
    }

    var shouldShowPendingUpdateBanner: Bool {
        guard let pending = pendingUpdateVersion else { return false }
        return pending != dismissedPendingVersion
    }

    private func setupGatewayCallbacks() {
        gateway.onAuthExpired = { [weak self] in
            Task { @MainActor in
                guard let self else { return }
                LiveActivityManager.shared.clearSavedSession()
                let curPath = await self.bridge.currentPath()
                if !curPath.hasPrefix("/__agy/login"),
                   let loginURL = self.gateway.url(forPath: "/__agy/login") {
                    self.bridge.load(url: loginURL)
                }
            }
        }
        gateway.onUpstreamFailed = { [weak self] failedOrigin in
            Task { @MainActor in
                guard let self, self.config.hasAnyRoute else { return }
                if self.activeOrigin == nil || self.activeOrigin == failedOrigin {
                    self.needsReconnectRecovery = true
                }
                if self.isInForeground {
                    self.scheduleReconnectRetryLoop()
                }
                guard !self.isRouting, Date().timeIntervalSince(self.lastRouteCheckAt) >= 2.0 else { return }
                await self.evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
            }
        }
        gateway.onFirstLiveHTMLServed = { [weak self] in
            Task { @MainActor in
                try? await Task.sleep(nanoseconds: 800_000_000)
                await self?.checkOfflineBundleUpdate(force: false)
            }
        }
        pathWatcher.onPathChanged = { [weak self] isSatisfied in
            Task { @MainActor in
                guard let self, self.config.hasAnyRoute else { return }
                if isSatisfied {
                    let recoveredFromOffline = !self.lastPathSatisfied
                    self.lastPathSatisfied = true
                    if recoveredFromOffline {
                        self.needsReconnectRecovery = true
                        self.shouldResetConnectionsOnRecovery = true
                    }
                    if self.isInForeground {
                        await self.evaluateAndConnect(forceSwitch: false, showToastOnSwitch: true)
                    }
                } else {
                    self.lastPathSatisfied = false
                    self.needsReconnectRecovery = true
                    self.shouldResetConnectionsOnRecovery = true
                    if self.activeOrigin != nil {
                        self.showToast("网络已断开，等待恢复连接…")
                    }
                }
            }
        }
    }

    func ensureGatewayStartedAndRecoverIfNeeded() async {
        do {
            let port = try await gateway.ensureStarted()
            let previousPort = lastBoundGatewayPort
            lastBoundGatewayPort = port
            gatewayReady = (port > 0)
            bridge.configureLocalGateway(
                host: "127.0.0.1",
                gateCookieName: LocalGateway.localGateCookieName,
                gateToken: gateway.gateToken
            )
            if hasLoadedInitialPage && previousPort != 0 && port != previousPort {
                let path = await bridge.currentPath()
                if let reloadURL = gateway.url(forPath: path) {
                    bridge.load(url: reloadURL)
                }
            }
        } catch {
            gatewayReady = false
        }
    }

    private func migrateLegacyWebViewSessionIfNeeded() async {
        guard SessionCookieStore.shared.load() == nil else { return }
        let cookies = await withCheckedContinuation { (cont: CheckedContinuation<[HTTPCookie], Never>) in
            WKWebsiteDataStore.default().httpCookieStore.getAllCookies { list in
                cont.resume(returning: list)
            }
        }
        let allowedHosts = Set(config.allOrigins.compactMap { URLComponents(string: $0.origin)?.host?.lowercased() })
        guard !allowedHosts.isEmpty else { return }
        let now = Date()
        let picked = cookies
            .filter { c in
                guard c.name == "agy_session", !c.value.isEmpty else { return false }
                if let exp = c.expiresDate, exp <= now { return false }
                let domain = c.domain.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "."))
                return allowedHosts.contains { host in
                    host == domain || host.hasSuffix("." + domain)
                }
            }
            .max(by: { ($0.expiresDate ?? .distantFuture) < ($1.expiresDate ?? .distantFuture) })
        if let picked {
            SessionCookieStore.shared.save(picked.value)
        }
    }

    func onWillEnterForeground() {
        Task {
            await ensureGatewayStartedAndRecoverIfNeeded()
        }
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
        hasStartedInitialBoot = true
        hasLoadedInitialPage = true

        Task {
            await ensureGatewayStartedAndRecoverIfNeeded()
            gateway.switchUpstream(to: origin)
            pushNativeBridgeState()

            let token = comps.queryItems?.first(where: { $0.name == "t" })?.value?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if comps.path == "/__agy/login", !token.isEmpty {
                pendingAutoEnrollToken = token
                LiveActivityManager.shared.clearSavedSession()
                var loginComps = URLComponents()
                loginComps.path = "/__agy/login"
                loginComps.queryItems = [URLQueryItem(name: "t", value: token)]
                if let loginURL = gateway.url(forPath: loginComps.string ?? "/__agy/login") {
                    bridge.load(url: loginURL)
                }
                showToast("扫码成功，正在自动登录…")
            } else {
                pendingAutoEnrollToken = nil
                if let homeURL = gateway.url(forPath: "/") {
                    bridge.load(url: homeURL)
                }
                showToast("已自动配置服务器地址")
            }
        }
        return nil
    }

    func onSceneBecomeActive() {
        isInForeground = true
        let awayDuration = enteredBackgroundAt.map { Date().timeIntervalSince($0) } ?? 0
        enteredBackgroundAt = nil

        PushCoordinator.shared.clearBadge()
        PushCoordinator.shared.refreshAuthorizationStatus()
        LiveActivityManager.shared.reconcileExistingActivities()
        guard config.hasAnyRoute else { return }

        // Keep Live Activity server sync independent so it never delays cold-start shell rendering.
        Task {
            await LiveActivityManager.shared.syncActiveActivitiesFromServer(force: false)
        }

        // Guard synchronously against duplicate onAppear + scenePhase triggers on cold start.
        if !hasStartedInitialBoot {
            hasStartedInitialBoot = true
            Task {
                await ensureGatewayStartedAndRecoverIfNeeded()
                await migrateLegacyWebViewSessionIfNeeded()

                let initialPath = PushCoordinator.shared.consumeDeepLinkPath() ?? "/"
                dismissEndedLiveActivityIfConversation(initialPath)
                if bundleStore.hasActiveBundle && SessionCookieStore.shared.load() != nil {
                    // Render cached offline SPA immediately (0ms) WITHOUT seeding a potentially
                    // dead lastActiveOrigin (e.g. Wi-Fi LAN after switching to 5G). Dynamic
                    // requests wait cleanly in LocalGateway until evaluateAndConnect resolves
                    // the real reachable route and calls setUpstream(_:).
                    if let localURL = gateway.url(forPath: initialPath) {
                        hasLoadedInitialPage = true
                        bridge.load(url: localURL)
                    }
                    Task {
                        await evaluateAndConnect(forceSwitch: false, showToastOnSwitch: true)
                        await checkOfflineBundleUpdate(force: false)
                    }
                    return
                }
                if !initialPath.isEmpty && initialPath != "/" {
                    PushCoordinator.shared.pendingDeepLinkPath = initialPath
                }
                await evaluateAndConnect(forceSwitch: false, showToastOnSwitch: true)
            }
            return
        }

        Task {
            await ensureGatewayStartedAndRecoverIfNeeded()

            // Returning from background / weak network: proactively mark recovery so stale
            // half-open TCP/WebSocket tunnels get flushed instead of staying frozen.
            if hasLoadedInitialPage && activeOrigin != nil && awayDuration >= 10.0 && gateway.needsReconnectAfterBackground(awayDuration: awayDuration) {
                needsReconnectRecovery = true
                shouldResetConnectionsOnRecovery = true
            }

            // Warm resume: jump deep link in-place and re-probe routes if stale or recovering.
            if activeOrigin != nil && !isOffline && !needsReconnectRecovery {
                openPendingDeepLinkIfPossible()
                if Date().timeIntervalSince(lastBundleCheckAt) >= 300.0 {
                    Task {
                        await checkOfflineBundleUpdate(force: false)
                    }
                }
                if Date().timeIntervalSince(lastRouteCheckAt) < 8.0 && awayDuration < 8.0 {
                    return
                }
            }
            await evaluateAndConnect(forceSwitch: false, showToastOnSwitch: true)
        }
    }

    func onSceneEnteredBackground() {
        isInForeground = false
        enteredBackgroundAt = Date()
        cancelReconnectRetryLoop()
    }

    private func scheduleReconnectRetryLoop() {
        guard isInForeground, config.hasAnyRoute, reconnectRetryTask == nil else { return }
        isReconnectingAfterWeakNet = true
        reconnectRetryTask = Task { [weak self] in
            let delays: [UInt64] = [1_500, 3_000, 5_000, 8_000, 12_000]
            var attempt = 0
            while !Task.isCancelled {
                let ms = delays[min(attempt, delays.count - 1)]
                attempt += 1
                try? await Task.sleep(nanoseconds: ms * 1_000_000)
                guard !Task.isCancelled else { break }
                guard let self else { break }
                let stillNeeds = await MainActor.run {
                    self.isInForeground && (self.activeOrigin == nil || self.needsReconnectRecovery)
                }
                if !stillNeeds { break }
                await self.evaluateAndConnect(forceSwitch: false, showToastOnSwitch: true)
            }
            guard !Task.isCancelled else { return }
            await MainActor.run {
                guard !Task.isCancelled else { return }
                self?.reconnectRetryTask = nil
                if self?.activeOrigin != nil && self?.needsReconnectRecovery == false {
                    self?.isReconnectingAfterWeakNet = false
                }
            }
        }
    }

    private func cancelReconnectRetryLoop() {
        reconnectRetryTask?.cancel()
        reconnectRetryTask = nil
        isReconnectingAfterWeakNet = false
    }

    func evaluateAndConnect(forceSwitch: Bool, showToastOnSwitch: Bool) async {
        guard config.hasAnyRoute else { return }
        guard !isRouting else { return }
        await ensureGatewayStartedAndRecoverIfNeeded()
        isRouting = true
        lastRouteCheckAt = Date()
        defer { isRouting = false }

        let (best, all) = await NetworkRouter.findBestRoute(config: config, cellularOnly: pathWatcher.cellularOnly)
        probeResults = all

        guard let target = best else {
            let wasAlreadyRetrying = isReconnectingAfterWeakNet
            needsReconnectRecovery = true
            if hasLoadedInitialPage && activeOrigin == nil {
                gateway.failAllWaiters()
                if !wasAlreadyRetrying {
                    showToast("当前网络暂不可达，正在自动重试…")
                }
            } else if !hasLoadedInitialPage && !bundleStore.hasActiveBundle {
                isOffline = true
            } else if activeOrigin == nil {
                isOffline = true
            } else if !wasAlreadyRetrying {
                showToast("当前网络暂不可达，正在自动重试…")
            }
            scheduleReconnectRetryLoop()
            return
        }

        let wasOffline = isOffline
        let wasRecovering = needsReconnectRecovery || wasOffline
        let shouldReset = shouldResetConnectionsOnRecovery || wasOffline
        isOffline = false
        needsReconnectRecovery = false
        shouldResetConnectionsOnRecovery = false
        cancelReconnectRetryLoop()
        let current = activeOrigin

        if current == nil || !hasLoadedInitialPage {
            let alreadyShowingShell = hasLoadedInitialPage
            let deepLink = alreadyShowingShell ? nil : (PushCoordinator.shared.consumeDeepLinkPath() ?? "/")
            if let deepLink {
                dismissEndedLiveActivityIfConversation(deepLink)
            }
            activeOrigin = target.origin
            activeKind = target.kind
            activeLatencyMs = target.latencyMs
            config.lastActiveOrigin = target.origin
            config.save()
            hasLoadedInitialPage = true
            gateway.setUpstream(target.origin)
            pushNativeBridgeState()
            if !alreadyShowingShell, let deepLink, let localURL = gateway.url(forPath: deepLink) {
                bridge.load(url: localURL)
            } else if alreadyShowingShell {
                // Trigger online event + blank-root recovery if initial RPCs failed while offline.
                bridge.notifyNetworkRecovered()
                Task {
                    await syncDiscoveredLANRoutes()
                    await registerAPNSIfPossible()
                    await syncLiveActivityTokensIfPossible()
                    openPendingDeepLinkIfPossible()
                }
            }
            if showToastOnSwitch, let ms = target.latencyMs {
                showToast("已连接\(target.kind.displayName) · \(ms)ms")
            }
            return
        }

        if current == target.origin {
            activeKind = target.kind
            activeLatencyMs = target.latencyMs
            if gateway.activeUpstream != target.origin {
                gateway.setUpstream(target.origin)
            } else if wasRecovering {
                if shouldReset {
                    gateway.resetConnectionsForReconnect(minTaskAge: 4.0, includeStaticAssets: false)
                }
                bridge.notifyNetworkRecovered()
                if showToastOnSwitch, shouldReset, let ms = target.latencyMs {
                    showToast("已恢复连接\(target.kind.displayName) · \(ms)ms")
                }
            }
            pushNativeBridgeState()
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
            if wasRecovering {
                if shouldReset {
                    gateway.resetConnectionsForReconnect(minTaskAge: 4.0, includeStaticAssets: false)
                }
                bridge.notifyNetworkRecovered()
                if showToastOnSwitch, shouldReset {
                    showToast("已恢复连接\(activeKind.displayName)")
                }
            }
            openPendingDeepLinkIfPossible()
        }
    }

    func switchToRoute(_ targetOrigin: String, kind: RouteKind, latencyMs: Int?, currentReachable: Bool, showToast shouldToast: Bool) async {
        guard let norm = ServerConfig.normalizeOrigin(targetOrigin) else { return }
        await ensureGatewayStartedAndRecoverIfNeeded()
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

        // Hot-swap upstream in LocalGateway: zero page reload, zero white flash, draft preserved.
        gateway.switchUpstream(to: norm)
        pushNativeBridgeState()

        if !hasLoadedInitialPage {
            hasLoadedInitialPage = true
            if let localURL = gateway.url(forPath: deepLink ?? "/") {
                bridge.load(url: localURL)
            }
        } else {
            bridge.notifyNetworkRecovered()
            if let deepLink {
                await bridge.navigateInPlace(path: deepLink, fallbackOrigin: gateway.baseOrigin)
            }
        }

        if shouldToast {
            if let ms = latencyMs {
                showToast("已无感切换至\(kind.displayName) · \(ms)ms")
            } else {
                showToast("已无感切换至\(kind.displayName)")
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
        guard let url else { return }
        // Never overwrite activeOrigin with the loopback gateway URL (127.0.0.1).
        isOffline = false

        // Skip post-auth sync while on login page; clear stale saved session cookie if redirected to login
        if url.path.hasPrefix("/__agy/login") {
            dismissLaunchOverlay()
            LiveActivityManager.shared.clearSavedSession()
            if let tok = pendingAutoEnrollToken {
                pendingAutoEnrollToken = nil
                Task {
                    await bridge.autoSubmitEnrollmentFormIfMatches(token: tok)
                }
            }
            return
        }

        // Wait until evaluateAndConnect resolves the real upstream before issuing sync APIs.
        guard activeOrigin != nil else { return }

        pushNativeBridgeState()
        Task {
            await LiveActivityManager.shared.syncSessionCookies(from: bridge.currentWebView, activeOrigin: activeOrigin)
            await syncDiscoveredLANRoutes()
            await registerAPNSIfPossible()
            await syncLiveActivityTokensIfPossible()
            await LiveActivityManager.shared.syncActiveActivitiesFromServer(force: false)
            openPendingDeepLinkIfPossible()
            await checkOfflineBundleUpdate(force: false)
        }
    }

    func onPageLoadFailed(url: URL?) {
        // If loading failed (for example, walked out of Wi-Fi while on LAN or listener stopped), recover immediately.
        guard config.hasAnyRoute else { return }
        Task {
            await ensureGatewayStartedAndRecoverIfNeeded()
            await evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
        }
    }

    func openPendingDeepLinkIfPossible() {
        guard gatewayReady || gateway.port > 0,
              let path = PushCoordinator.shared.consumeDeepLinkPath() else { return }
        dismissEndedLiveActivityIfConversation(path)
        let fallback = gateway.baseOrigin
        Task {
            await bridge.navigateInPlace(path: path, fallbackOrigin: fallback)
        }
    }

    func refreshOfflineCacheStats() {
        offlineBundleVersion = bundleStore.activeVersion
        pendingUpdateVersion = bundleStore.pendingVersion
        offlineBundleSizeBytes = bundleStore.diskUsageBytes()
    }

    func checkOfflineBundleUpdate(force: Bool) async {
        guard let upstream = activeOrigin ?? gateway.activeUpstream,
              let session = SessionCookieStore.shared.load(),
              !session.isEmpty else {
            return
        }
        if !force && Date().timeIntervalSince(lastBundleCheckAt) < 60.0 {
            return
        }
        guard !isCheckingBundleUpdate else { return }
        isCheckingBundleUpdate = true
        lastBundleCheckAt = Date()
        defer {
            isCheckingBundleUpdate = false
            refreshOfflineCacheStats()
        }

        let result = await bundleStore.syncIfNeeded(upstreamOrigin: upstream, sessionToken: session)
        refreshOfflineCacheStats()
        switch result {
        case .installedFirstTime:
            pushNativeBridgeState()
            if force {
                showToast("离线界面已缓存完成")
            }
        case .csrfUpdated:
            if force {
                showToast("已是最新界面版本")
            }
        case .updateReady(let version):
            if dismissedPendingVersion != version || force {
                dismissedPendingVersion = nil
            }
            pendingUpdateVersion = version
            if force {
                showToast("发现新版本界面，点击顶部提示即可更新")
            }
        case .upToDate:
            if force {
                showToast("已是最新界面版本")
            }
        case .unsupportedServer:
            if force {
                showToast("电脑端 agy-server 需升级以支持离线缓存")
            }
        case .unauthorized:
            if force {
                showToast("请先登录后再检查更新")
            }
        case .failed(let msg):
            if force {
                showToast("检查更新失败：\(msg)")
            }
        }
    }

    func applyPendingBundleUpdate() {
        if bundleStore.activatePendingVersion() {
            dismissedPendingVersion = nil
            refreshOfflineCacheStats()
            pushNativeBridgeState()
            if let homeURL = gateway.url(forPath: "/") {
                bridge.load(url: homeURL)
            }
            showToast("已切换到新版本界面")
        }
    }

    func dismissPendingUpdateBanner() {
        dismissedPendingVersion = pendingUpdateVersion
    }

    func clearOfflineBundleCache() {
        bundleStore.clearAll()
        dismissedPendingVersion = nil
        refreshOfflineCacheStats()
        pushNativeBridgeState()
        showToast("已清理离线界面缓存")
    }

    private func pushNativeBridgeState() {
        bridge.syncNativeBridgeState(
            apnsEnabled: config.pushEnabled,
            apnsReady: config.pushEnabled ? lastAPNSReady : false,
            apnsHint: config.pushEnabled ? lastAPNSHint : nil,
            activeOrigin: activeOrigin,
            activeKind: activeKind.rawValue,
            activeLatencyMs: activeLatencyMs,
            offlineVersion: bundleStore.activeVersion
        )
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
            lastAPNSReady = false
            lastAPNSHint = nil
            pushNativeBridgeState()
            return
        }
        guard let token = PushCoordinator.shared.deviceTokenHex else {
            let hint: String
            if PushCoordinator.shared.authorizationStatus == .denied {
                hint = "请在 iPhone「设置 → 通知 → Antigravity」中开启允许通知。"
            } else {
                hint = "正在向系统申请推送权限，真机签名运行后会自动激活。"
            }
            lastAPNSReady = false
            lastAPNSHint = hint
            pushNativeBridgeState()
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
                lastAPNSReady = true
                lastAPNSHint = nil
                pushNativeBridgeState()
            } else {
                lastAPNSReady = false
                lastAPNSHint = "设备已登记，请在 Mac 端配置 ~/.agy-remote/apns.json 后重启 agy-server 即可开启原生推送。"
                pushNativeBridgeState()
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
                lastAPNSReady = false
                lastAPNSHint = nil
                pushNativeBridgeState()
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
