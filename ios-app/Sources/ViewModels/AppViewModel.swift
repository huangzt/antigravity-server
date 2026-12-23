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
    @Published var isLoadingDirectOnline: Bool = false
    @Published var showSettingsSheet: Bool = false
    @Published var toastMessage: String?
    @Published var offlineBundleVersion: String?
    @Published var offlineBundleSizeBytes: Int64 = 0
    @Published var pendingUpdateVersion: String?
    @Published var isCheckingBundleUpdate: Bool = false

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
    private var lastObservedPathFingerprint = ""
    private var enteredBackgroundAt: Date?
    private var needsReconnectRecovery = false
    private var shouldResetConnectionsOnRecovery = false
    private var shouldForceFullResetOnRecovery = false
    private var isReconnectingAfterWeakNet = false
    private var pendingRouteReeval = false
    private var pendingForceSwitch = false
    private var gatewayEnsureTask: Task<Bool, Never>?
    private var gatewayEnsureIncludesProbe = false
    private var reconnectRetryTask: Task<Void, Never>?
    private var bundleCheckLoopTask: Task<Void, Never>?
    private var lastAPNSReady = false
    private var lastAPNSHint: String?
    private var dismissedPendingVersion: String?
    private var toastTask: Task<Void, Never>?
    private var pendingAutoEnrollToken: String?
    private var pendingDirectOnlinePath: String?
    private var directOnlineLoadingTimeoutTask: Task<Void, Never>?

    init() {
        let loaded = ServerConfig.load()
        self.config = loaded
        refreshOfflineCacheStats()
        setupObservers()
        setupGatewayCallbacks()
        pathWatcher.start()
        if loaded.offlineModeEnabled {
            Task {
                await ensureGatewayStartedAndRecoverIfNeeded()
            }
        }
    }

    var shouldShowPendingUpdateBanner: Bool {
        guard config.offlineModeEnabled, let pending = pendingUpdateVersion else { return false }
        return pending != dismissedPendingVersion
    }

    private func setupGatewayCallbacks() {
        gateway.onAuthExpired = { [weak self] in
            Task { @MainActor in
                guard let self, self.config.offlineModeEnabled else { return }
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
                guard let self, self.config.offlineModeEnabled, self.config.hasAnyRoute else { return }
                if self.activeOrigin == nil || self.activeOrigin == failedOrigin {
                    self.needsReconnectRecovery = true
                }
                if self.isInForeground {
                    self.scheduleReconnectRetryLoop()
                }
                if self.isRouting {
                    self.pendingRouteReeval = true
                    self.pendingForceSwitch = true
                    return
                }
                guard Date().timeIntervalSince(self.lastRouteCheckAt) >= 0.8 else { return }
                await self.evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
            }
        }
        gateway.onFirstLiveHTMLServed = { [weak self] in
            Task { @MainActor in
                try? await Task.sleep(nanoseconds: 800_000_000)
                guard let self, self.config.offlineModeEnabled else { return }
                await self.checkOfflineBundleUpdate(force: false)
            }
        }
        pathWatcher.onPathChanged = { [weak self] isSatisfied, fingerprint, _ in
            Task { @MainActor in
                guard let self, self.config.hasAnyRoute else { return }
                let interfaceChanged = !self.lastObservedPathFingerprint.isEmpty && fingerprint != self.lastObservedPathFingerprint
                self.lastObservedPathFingerprint = fingerprint
                if isSatisfied {
                    let recoveredFromOffline = !self.lastPathSatisfied
                    self.lastPathSatisfied = true
                    if recoveredFromOffline || interfaceChanged {
                        self.needsReconnectRecovery = true
                        self.shouldResetConnectionsOnRecovery = true
                        self.shouldForceFullResetOnRecovery = true
                        if self.isInForeground && self.config.offlineModeEnabled && self.hasLoadedInitialPage {
                            self.gateway.prepareForRouteChange()
                        }
                    }
                    if self.isInForeground {
                        await self.evaluateAndConnect(forceSwitch: interfaceChanged, showToastOnSwitch: true)
                    }
                } else {
                    self.lastPathSatisfied = false
                    self.needsReconnectRecovery = true
                    self.shouldResetConnectionsOnRecovery = true
                    self.shouldForceFullResetOnRecovery = true
                    if self.config.offlineModeEnabled && self.hasLoadedInitialPage {
                        self.gateway.prepareForRouteChange()
                    }
                    if self.activeOrigin != nil {
                        self.showToast("网络已断开，等待恢复连接…")
                    }
                }
            }
        }
    }

    @discardableResult
    func ensureGatewayStartedAndRecoverIfNeeded(forceProbe: Bool = false) async -> Bool {
        guard config.offlineModeEnabled else {
            gatewayReady = false
            return false
        }
        if let existing = gatewayEnsureTask {
            let restartedByExisting = await existing.value
            if !forceProbe || restartedByExisting || gatewayEnsureIncludesProbe {
                return restartedByExisting
            }
        }
        gatewayEnsureIncludesProbe = forceProbe
        let task = Task { @MainActor () -> Bool in
            do {
                var didRestartListener = false
                let previousPort = lastBoundGatewayPort
                let port: UInt16
                if forceProbe && gateway.port > 0 {
                    let alive = await gateway.probeListenerAlive(timeout: 0.35)
                    if !alive {
                        port = try await gateway.restartListener()
                        didRestartListener = true
                    } else {
                        port = try await gateway.ensureStarted()
                    }
                } else {
                    port = try await gateway.ensureStarted()
                }
                lastBoundGatewayPort = port
                gatewayReady = (port > 0)
                bridge.configureLocalGateway(
                    host: "127.0.0.1",
                    gateCookieName: LocalGateway.localGateCookieName,
                    gateToken: gateway.gateToken
                )
                if didRestartListener {
                    needsReconnectRecovery = true
                    shouldResetConnectionsOnRecovery = true
                    shouldForceFullResetOnRecovery = true
                }
                if hasLoadedInitialPage && previousPort != 0 && port != previousPort {
                    let path = await bridge.currentPath()
                    if let reloadURL = gateway.url(forPath: path) {
                        bridge.load(url: reloadURL)
                    }
                } else if hasLoadedInitialPage && didRestartListener && gateway.activeUpstream != nil {
                    bridge.notifyNetworkRecovered()
                }
                return didRestartListener
            } catch {
                gatewayReady = false
                return false
            }
        }
        gatewayEnsureTask = task
        let result = await task.value
        if gatewayEnsureTask == task {
            gatewayEnsureTask = nil
            gatewayEnsureIncludesProbe = false
        }
        return result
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
        guard config.offlineModeEnabled else { return }
        Task {
            await ensureGatewayStartedAndRecoverIfNeeded(forceProbe: true)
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
            next.manualLANURLs = [lan]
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
            if !next.manualLANURLs.contains(origin) {
                next.manualLANURLs.insert(origin, at: 0)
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
            let token = comps.queryItems?.first(where: { $0.name == "t" })?.value?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let isEnroll = comps.path == "/__agy/login" && !token.isEmpty
            pendingAutoEnrollToken = isEnroll ? token : nil
            if isEnroll {
                LiveActivityManager.shared.clearSavedSession()
            }
            var loginComps = URLComponents()
            loginComps.path = "/__agy/login"
            loginComps.queryItems = [URLQueryItem(name: "t", value: token)]
            let targetPath = isEnroll ? (loginComps.string ?? "/__agy/login") : "/"

            if config.offlineModeEnabled {
                await ensureGatewayStartedAndRecoverIfNeeded()
                gateway.switchUpstream(to: origin)
                pushNativeBridgeState()
                if let url = gateway.url(forPath: targetPath) {
                    bridge.load(url: url)
                }
            } else {
                pushNativeBridgeState()
                if let url = URL(string: origin + targetPath) {
                    bridge.load(url: url)
                }
            }
            showToast(isEnroll ? "扫码成功，正在自动登录…" : "已自动配置服务器地址")
        }
        return nil
    }

    func onSceneBecomeActive() {
        isInForeground = true
        let awayDuration = enteredBackgroundAt.map { Date().timeIntervalSince($0) } ?? 0
        enteredBackgroundAt = nil

        let livePath = pathWatcher.refreshCurrentPathSync()
        let curFingerprint = livePath.fingerprint
        let curSatisfied = livePath.isSatisfied
        let pathChangedWhileAway = !lastObservedPathFingerprint.isEmpty && !curFingerprint.isEmpty && curFingerprint != lastObservedPathFingerprint
        if !curFingerprint.isEmpty {
            lastObservedPathFingerprint = curFingerprint
        }
        lastPathSatisfied = curSatisfied

        PushCoordinator.shared.clearBadge()
        PushCoordinator.shared.refreshAuthorizationStatus()
        LiveActivityManager.shared.reconcileExistingActivities()
        guard config.hasAnyRoute else { return }
        if config.offlineModeEnabled {
            startBundleCheckLoop()
        }

        // Keep Live Activity server sync independent so it never delays cold-start shell rendering.
        Task {
            await LiveActivityManager.shared.syncActiveActivitiesFromServer(force: false)
        }

        // Guard synchronously against duplicate onAppear + scenePhase triggers on cold start.
        if !hasStartedInitialBoot {
            hasStartedInitialBoot = true
            if !config.offlineModeEnabled {
                beginDirectOnlineLoading()
            }
            Task {
                let initialPath = PushCoordinator.shared.consumeDeepLinkPath() ?? "/"
                dismissEndedLiveActivityIfConversation(initialPath)
                if config.offlineModeEnabled {
                    await ensureGatewayStartedAndRecoverIfNeeded()
                    await migrateLegacyWebViewSessionIfNeeded()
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
                            await checkOfflineBundleUpdate(force: false, autoApply: true)
                        }
                        return
                    }
                }
                if !initialPath.isEmpty && initialPath != "/" {
                    PushCoordinator.shared.pendingDeepLinkPath = initialPath
                }
                await evaluateAndConnect(forceSwitch: false, showToastOnSwitch: true)
            }
            return
        }

        let longBackground = awayDuration >= 60.0
        let staleOnWake = hasLoadedInitialPage && config.offlineModeEnabled && (
            pathChangedWhileAway
            || !curSatisfied
            || longBackground
            || (activeOrigin != nil && awayDuration >= 5.0 && gateway.needsReconnectAfterBackground(awayDuration: awayDuration))
        )
        if staleOnWake {
            // Immediately drop dead upstream tunnels BEFORE WKWebView fires foreground
            // RPCs into them; new requests wait cleanly in LocalGateway.waitForUpstream.
            gateway.prepareForRouteChange()
            needsReconnectRecovery = true
            shouldResetConnectionsOnRecovery = true
            if longBackground || pathChangedWhileAway || !curSatisfied {
                shouldForceFullResetOnRecovery = true
            }
        }

        Task {
            let didRestartListener = config.offlineModeEnabled
                ? await ensureGatewayStartedAndRecoverIfNeeded(
                    forceProbe: awayDuration >= 5.0 || pathChangedWhileAway || (hasLoadedInitialPage && activeOrigin == nil)
                )
                : false

            // Returning from background, interface switch, or weak network: proactively mark recovery
            // so stale half-open TCP/WebSocket tunnels get flushed instead of staying frozen.
            let shouldForceFull = longBackground || didRestartListener || pathChangedWhileAway || !curSatisfied
            let shouldRecover = hasLoadedInitialPage && (
                staleOnWake
                || shouldForceFull
                || (activeOrigin != nil && awayDuration >= 5.0 && config.offlineModeEnabled && gateway.needsReconnectAfterBackground(awayDuration: awayDuration))
            )
            if shouldRecover {
                needsReconnectRecovery = true
                shouldResetConnectionsOnRecovery = true
                if shouldForceFull {
                    shouldForceFullResetOnRecovery = true
                }
            }

            // Warm resume: jump deep link in-place and re-probe routes if stale or recovering.
            if activeOrigin != nil && !isOffline && !needsReconnectRecovery {
                openPendingDeepLinkIfPossible()
                if config.offlineModeEnabled {
                    let shouldAutoApply = awayDuration >= 10.0
                    if shouldAutoApply && bundleStore.pendingVersion != nil {
                        applyPendingBundleUpdate(preservePath: true, toast: "已自动更新到最新界面")
                    } else if shouldAutoApply || Date().timeIntervalSince(lastBundleCheckAt) >= 15.0 {
                        Task {
                            await checkOfflineBundleUpdate(force: false, autoApply: shouldAutoApply)
                        }
                    }
                }
                if Date().timeIntervalSince(lastRouteCheckAt) < 8.0 && awayDuration < 8.0 && !pathChangedWhileAway {
                    if config.offlineModeEnabled && hasLoadedInitialPage {
                        bridge.recoverIfBlankRoot()
                    }
                    return
                }
            }
            await evaluateAndConnect(forceSwitch: pathChangedWhileAway, showToastOnSwitch: true)
        }
    }

    func onSceneEnteredBackground() {
        isInForeground = false
        enteredBackgroundAt = Date()
        cancelReconnectRetryLoop()
        cancelBundleCheckLoop()
    }

    private func startBundleCheckLoop() {
        guard isInForeground, config.offlineModeEnabled, config.hasAnyRoute, bundleCheckLoopTask == nil else { return }
        bundleCheckLoopTask = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 60_000_000_000)
                guard !Task.isCancelled, let self, self.isInForeground else { break }
                if self.activeOrigin != nil && !self.isOffline && !self.needsReconnectRecovery {
                    await self.checkOfflineBundleUpdate(force: false, autoApply: false)
                }
            }
            await MainActor.run { [weak self] in
                self?.bundleCheckLoopTask = nil
            }
        }
    }

    private func cancelBundleCheckLoop() {
        bundleCheckLoopTask?.cancel()
        bundleCheckLoopTask = nil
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
        if isRouting {
            pendingRouteReeval = true
            if forceSwitch {
                pendingForceSwitch = true
            }
            return
        }
        isRouting = true
        defer { isRouting = false }

        var nextForceSwitch = forceSwitch
        for _ in 0..<3 {
            pendingRouteReeval = false
            pendingForceSwitch = false
            await performEvaluateAndConnect(forceSwitch: nextForceSwitch, showToastOnSwitch: showToastOnSwitch)
            if !pendingRouteReeval {
                break
            }
            nextForceSwitch = pendingForceSwitch
        }
    }

    private func performEvaluateAndConnect(forceSwitch: Bool, showToastOnSwitch: Bool) async {
        if config.offlineModeEnabled {
            await ensureGatewayStartedAndRecoverIfNeeded()
        }
        lastRouteCheckAt = Date()

        let (best, all) = await NetworkRouter.findBestRoute(config: config, cellularOnly: pathWatcher.cellularOnly)
        probeResults = all

        guard let target = best else {
            let wasAlreadyRetrying = isReconnectingAfterWeakNet
            needsReconnectRecovery = true
            if config.offlineModeEnabled && hasLoadedInitialPage && (activeOrigin == nil || gateway.activeUpstream == nil) {
                gateway.failAllWaiters()
                if !wasAlreadyRetrying {
                    showToast("当前网络暂不可达，正在自动重试…")
                }
            } else if !hasLoadedInitialPage && (!config.offlineModeEnabled || !bundleStore.hasActiveBundle) {
                endDirectOnlineLoading()
                isOffline = true
            } else if activeOrigin == nil {
                endDirectOnlineLoading()
                isOffline = true
            } else {
                if config.offlineModeEnabled && !gateway.hasActiveWebSocket {
                    gateway.failAllWaiters()
                }
                if !wasAlreadyRetrying {
                    showToast("当前网络暂不可达，正在自动重试…")
                }
            }
            scheduleReconnectRetryLoop()
            return
        }

        let wasOffline = isOffline
        let wasRecovering = needsReconnectRecovery || wasOffline
        let shouldReset = shouldResetConnectionsOnRecovery || wasOffline
        let forceFullReset = shouldForceFullResetOnRecovery
        isOffline = false
        needsReconnectRecovery = false
        shouldResetConnectionsOnRecovery = false
        shouldForceFullResetOnRecovery = false
        cancelReconnectRetryLoop()
        let current = activeOrigin

        if current == nil || !hasLoadedInitialPage {
            let alreadyShowingShell = config.offlineModeEnabled && hasLoadedInitialPage
            let pendingDirect = pendingDirectOnlinePath
            pendingDirectOnlinePath = nil
            let deepLink = alreadyShowingShell ? nil : (PushCoordinator.shared.consumeDeepLinkPath() ?? pendingDirect ?? "/")
            if let deepLink {
                dismissEndedLiveActivityIfConversation(deepLink)
            }
            activeOrigin = target.origin
            activeKind = target.kind
            activeLatencyMs = target.latencyMs
            config.lastActiveOrigin = target.origin
            config.save()
            hasLoadedInitialPage = true
            if config.offlineModeEnabled {
                gateway.setUpstream(target.origin)
            }
            pushNativeBridgeState()
            if !alreadyShowingShell, let deepLink {
                if config.offlineModeEnabled, let localURL = gateway.url(forPath: deepLink) {
                    bridge.load(url: localURL)
                } else if !config.offlineModeEnabled, let onlineURL = URL(string: target.origin + deepLink) {
                    beginDirectOnlineLoading()
                    if let session = SessionCookieStore.shared.load(), !session.isEmpty {
                        await bridge.seedSessionCookie(session, forOrigin: target.origin)
                    }
                    bridge.load(url: onlineURL)
                }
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
            let gatewayWasPrepared = config.offlineModeEnabled && (gateway.activeUpstream == nil)
            if config.offlineModeEnabled && gateway.activeUpstream != target.origin {
                gateway.setUpstream(target.origin)
            }
            if wasRecovering || gatewayWasPrepared {
                if config.offlineModeEnabled {
                    if gatewayWasPrepared {
                        // Dead tunnels were already cleared before probing; parked
                        // requests just unblocked on setUpstream(target.origin).
                    } else if shouldReset {
                        if forceFullReset {
                            gateway.resetConnectionsForReconnect(minTaskAge: 0, includeStaticAssets: true, forceCloseWebSockets: true)
                        } else {
                            gateway.resetConnectionsForReconnect(minTaskAge: 2.0, includeStaticAssets: false, forceCloseWebSockets: false)
                        }
                        try? await Task.sleep(nanoseconds: 40_000_000)
                    } else {
                        gateway.notifyUpstreamRecovered()
                    }
                }
                bridge.notifyNetworkRecovered()
                if showToastOnSwitch, (shouldReset || gatewayWasPrepared), let ms = target.latencyMs {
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
            let gatewayWasPrepared = config.offlineModeEnabled && (gateway.activeUpstream == nil)
            if gatewayWasPrepared, let curOrigin = current {
                gateway.setUpstream(curOrigin)
            }
            if wasRecovering || gatewayWasPrepared {
                if config.offlineModeEnabled {
                    if gatewayWasPrepared {
                        // Parked requests just unblocked on setUpstream(curOrigin).
                    } else if shouldReset {
                        if forceFullReset {
                            gateway.resetConnectionsForReconnect(minTaskAge: 0, includeStaticAssets: true, forceCloseWebSockets: true)
                        } else {
                            gateway.resetConnectionsForReconnect(minTaskAge: 2.0, includeStaticAssets: false, forceCloseWebSockets: false)
                        }
                        try? await Task.sleep(nanoseconds: 40_000_000)
                    } else {
                        gateway.notifyUpstreamRecovered()
                    }
                }
                bridge.notifyNetworkRecovered()
                if showToastOnSwitch, (shouldReset || gatewayWasPrepared) {
                    showToast("已恢复连接\(activeKind.displayName)")
                }
            }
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

        if config.offlineModeEnabled {
            await ensureGatewayStartedAndRecoverIfNeeded()
            let gatewayWasPrepared = (gateway.activeUpstream == nil)
            // Hot-swap upstream in LocalGateway: zero page reload, zero white flash, draft preserved.
            gateway.switchUpstream(to: norm)
            pushNativeBridgeState()

            if !hasLoadedInitialPage {
                hasLoadedInitialPage = true
                if let localURL = gateway.url(forPath: deepLink ?? "/") {
                    bridge.load(url: localURL)
                }
            } else {
                if !gatewayWasPrepared {
                    try? await Task.sleep(nanoseconds: 40_000_000)
                }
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
        } else {
            pushNativeBridgeState()
            if !hasLoadedInitialPage {
                hasLoadedInitialPage = true
                let targetPath = deepLink ?? "/"
                if let session = SessionCookieStore.shared.load(), !session.isEmpty {
                    await bridge.seedSessionCookie(session, forOrigin: norm)
                }
                if let onlineURL = URL(string: norm + targetPath) {
                    bridge.load(url: onlineURL)
                }
            } else if currentReachable {
                await bridge.handoff(to: norm, overridePath: deepLink)
            } else {
                let targetPath: String
                if let deepLink {
                    targetPath = deepLink
                } else {
                    targetPath = await bridge.currentPath()
                }
                if let session = SessionCookieStore.shared.load(), !session.isEmpty {
                    await bridge.seedSessionCookie(session, forOrigin: norm)
                }
                if let onlineURL = URL(string: norm + targetPath) {
                    bridge.load(url: onlineURL)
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
        endDirectOnlineLoading()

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

        if config.offlineModeEnabled && url.host == "127.0.0.1" {
            bridge.scheduleBlankRootCheck()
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
            if config.offlineModeEnabled {
                await checkOfflineBundleUpdate(force: false)
            }
        }
    }

    func onPageLoadFailed(url: URL?) {
        // If loading failed (for example, walked out of Wi-Fi while on LAN or listener stopped), recover immediately.
        guard config.hasAnyRoute else { return }
        Task {
            if config.offlineModeEnabled {
                await ensureGatewayStartedAndRecoverIfNeeded(forceProbe: true)
            }
            await evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
        }
    }

    func openPendingDeepLinkIfPossible() {
        let fallback: String
        if config.offlineModeEnabled {
            guard gatewayReady || gateway.port > 0 else { return }
            fallback = gateway.baseOrigin
        } else {
            guard let origin = activeOrigin else { return }
            fallback = origin
        }
        guard let path = PushCoordinator.shared.consumeDeepLinkPath() else { return }
        dismissEndedLiveActivityIfConversation(path)
        Task {
            await bridge.navigateInPlace(path: path, fallbackOrigin: fallback)
        }
    }

    func setOfflineModeEnabled(_ enabled: Bool) {
        guard enabled != config.offlineModeEnabled else { return }
        var next = config
        next.offlineModeEnabled = enabled
        config = next
        config.save()

        Task {
            let rawPath = await bridge.currentPath()
            let targetPath = (!rawPath.isEmpty && rawPath.hasPrefix("/") && !rawPath.hasPrefix("/__agy/login")) ? rawPath : "/"
            if enabled {
                endDirectOnlineLoading()
                pendingDirectOnlinePath = nil
                await LiveActivityManager.shared.syncSessionCookies(from: bridge.currentWebView, activeOrigin: activeOrigin)
                await ensureGatewayStartedAndRecoverIfNeeded()
                startBundleCheckLoop()
                if let origin = activeOrigin {
                    gateway.setUpstream(origin)
                    hasLoadedInitialPage = true
                    if let localURL = gateway.url(forPath: targetPath) {
                        bridge.load(url: localURL)
                    }
                    pushNativeBridgeState()
                    Task {
                        await checkOfflineBundleUpdate(force: false, autoApply: true)
                    }
                } else {
                    await evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
                }
                showToast("已开启离线加速")
            } else {
                cancelBundleCheckLoop()
                gateway.stop()
                gatewayReady = false
                beginDirectOnlineLoading()
                pendingDirectOnlinePath = targetPath
                hasLoadedInitialPage = false
                activeOrigin = nil
                _ = pathWatcher.refreshCurrentPathSync()
                showToast("已切换为直连在线网页")
                await evaluateAndConnect(forceSwitch: true, showToastOnSwitch: false)
            }
        }
    }

    private func beginDirectOnlineLoading() {
        isLoadingDirectOnline = true
        directOnlineLoadingTimeoutTask?.cancel()
        directOnlineLoadingTimeoutTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 12_000_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                self?.isLoadingDirectOnline = false
            }
        }
    }

    private func endDirectOnlineLoading() {
        directOnlineLoadingTimeoutTask?.cancel()
        directOnlineLoadingTimeoutTask = nil
        if isLoadingDirectOnline {
            isLoadingDirectOnline = false
        }
    }

    func refreshOfflineCacheStats() {
        offlineBundleVersion = bundleStore.activeVersion
        pendingUpdateVersion = bundleStore.pendingVersion
        offlineBundleSizeBytes = bundleStore.diskUsageBytes()
    }

    func checkOfflineBundleUpdate(force: Bool, autoApply: Bool = false) async {
        guard config.offlineModeEnabled else { return }
        guard let upstream = activeOrigin ?? gateway.activeUpstream,
              let session = SessionCookieStore.shared.load(),
              !session.isEmpty else {
            return
        }
        if !force && Date().timeIntervalSince(lastBundleCheckAt) < 15.0 {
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
            if dismissedPendingVersion != version || force || autoApply {
                dismissedPendingVersion = nil
            }
            pendingUpdateVersion = version
            if autoApply || force {
                applyPendingBundleUpdate(preservePath: true, toast: "已自动更新到最新界面")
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

    func applyPendingBundleUpdate(preservePath: Bool = true, toast: String? = nil) {
        guard bundleStore.activatePendingVersion() else { return }
        dismissedPendingVersion = nil
        refreshOfflineCacheStats()
        pushNativeBridgeState()
        let message = toast ?? "已切换到新版本界面"
        if preservePath {
            Task {
                let rawPath = await bridge.currentPath()
                let targetPath = (!rawPath.isEmpty && rawPath.hasPrefix("/") && !rawPath.hasPrefix("/__agy/login")) ? rawPath : "/"
                if let targetURL = gateway.url(forPath: targetPath) {
                    bridge.load(url: targetURL)
                }
                showToast(message)
            }
        } else {
            if let homeURL = gateway.url(forPath: "/") {
                bridge.load(url: homeURL)
            }
            showToast(message)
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
            offlineVersion: config.offlineModeEnabled ? bundleStore.activeVersion : nil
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

        var discoveredLAN: [String] = []
        var discoveredPublic: String?
        for item in discovered {
            guard let norm = ServerConfig.normalizeOrigin(item.url) else { continue }
            let isLAN = item.kind == "lan" || item.kind == "vpn" || ServerConfig.isLANOrigin(norm)
            if isLAN {
                if !discoveredLAN.contains(where: { $0.caseInsensitiveCompare(norm) == .orderedSame }) {
                    if norm.lowercased().hasPrefix("https://") {
                        discoveredLAN.insert(norm, at: 0)
                    } else {
                        discoveredLAN.append(norm)
                    }
                }
            } else if discoveredPublic == nil {
                discoveredPublic = norm
            }
        }

        var updated = config
        var changed = false

        if updated.publicURL.isEmpty, let pub = discoveredPublic {
            updated.publicURL = pub
            changed = true
        }

        // Replace stale auto-discovered DHCP IPs with the Mac's current live LAN list,
        // while always keeping user-entered/QR addresses, fixed HTTPS LAN domains, and
        // the currently active route.
        if !discoveredLAN.isEmpty {
            let manualSet = Set(updated.manualLANURLs.map { $0.lowercased() })
            let activeLower = activeOrigin?.lowercased()
            let preserved = updated.lanURLs.filter { entry in
                let lower = entry.lowercased()
                return manualSet.contains(lower)
                    || lower.hasPrefix("https://")
                    || (activeLower != nil && lower == activeLower)
            }

            var merged: [String] = []
            func appendUnique(_ u: String) {
                if !merged.contains(where: { $0.caseInsensitiveCompare(u) == .orderedSame }) {
                    merged.append(u)
                }
            }
            for u in discoveredLAN where u.lowercased().hasPrefix("https://") { appendUnique(u) }
            for u in preserved where u.lowercased().hasPrefix("https://") { appendUnique(u) }
            for u in preserved where !u.lowercased().hasPrefix("https://") { appendUnique(u) }
            for u in discoveredLAN where !u.lowercased().hasPrefix("https://") { appendUnique(u) }

            if merged != updated.lanURLs {
                updated.lanURLs = merged
                changed = true
            }
        }

        if changed {
            config = updated
            config.save()
            // Drop probe rows for pruned stale LAN IPs immediately.
            let validSet = Set(updated.allOrigins.map { $0.origin.lowercased() })
            probeResults.removeAll { !validSet.contains($0.origin.lowercased()) }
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
        if !next.lanURLs.contains(where: { $0.caseInsensitiveCompare(norm) == .orderedSame }) {
            next.lanURLs.append(norm)
        }
        if !next.manualLANURLs.contains(where: { $0.caseInsensitiveCompare(norm) == .orderedSame }) {
            next.manualLANURLs.append(norm)
        }
        if next != config {
            config = next
            config.save()
        }
        return true
    }

    func removeLANURL(_ origin: String) {
        var next = config
        next.lanURLs.removeAll { $0.caseInsensitiveCompare(origin) == .orderedSame }
        next.manualLANURLs.removeAll { $0.caseInsensitiveCompare(origin) == .orderedSame }
        config = next
        config.save()
        probeResults.removeAll { $0.origin.caseInsensitiveCompare(origin) == .orderedSame }
    }

    /// Temporary HTTP LAN IPs currently known to be unreachable (excluding active route
    /// and fixed HTTPS LAN domains), eligible for one-tap cleanup as long as at least
    /// one route remains configured.
    var pruneableUnreachableLANOrigins: [String] {
        let unreachableSet = Set(
            probeResults
                .filter { $0.kind == .lan && !$0.reachable }
                .map { $0.origin.lowercased() }
        )
        guard !unreachableSet.isEmpty else { return [] }
        let activeLower = activeOrigin?.lowercased()
        let candidates = config.lanURLs.filter { u in
            let lower = u.lowercased()
            return unreachableSet.contains(lower)
                && !lower.hasPrefix("https://")
                && lower != activeLower
        }
        let remainingCount = (config.publicURL.isEmpty ? 0 : 1) + (config.lanURLs.count - candidates.count)
        guard remainingCount > 0 else { return [] }
        return candidates
    }

    @discardableResult
    func pruneUnreachableLANURLs() -> Int {
        let toRemove = pruneableUnreachableLANOrigins
        guard !toRemove.isEmpty else { return 0 }
        let removeSet = Set(toRemove.map { $0.lowercased() })
        var next = config
        next.lanURLs.removeAll { removeSet.contains($0.lowercased()) }
        next.manualLANURLs.removeAll { removeSet.contains($0.lowercased()) }
        config = next
        config.save()
        probeResults.removeAll { removeSet.contains($0.origin.lowercased()) }
        showToast("已清理 \(toRemove.count) 个不可达局域网地址")
        return toRemove.count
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
