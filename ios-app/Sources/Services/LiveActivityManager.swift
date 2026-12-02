import Combine
import Foundation
import Security
import UIKit
import WebKit
#if canImport(ActivityKit)
import ActivityKit
#endif

private final class NoRedirectSessionDelegate: NSObject, URLSessionTaskDelegate {
    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        // Never follow 302 redirects to login/SSO/captive-portal HTML pages.
        completionHandler(nil)
    }
}

private enum SessionCookieKeychain {
    private static let service = "com.antigravity.mobile.session"
    private static let account = "agy_session_v1"

    static func save(_ value: String) {
        guard let data = value.data(using: .utf8), !value.isEmpty else {
            delete()
            return
        }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        SecItemDelete(query as CFDictionary)
        var attrs = query
        attrs[kSecValueData as String] = data
        // Readable even when the device is locked and woken in background by Push-to-Start.
        attrs[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
        SecItemAdd(attrs as CFDictionary, nil)
    }

    static func load() -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        guard status == errSecSuccess,
              let data = item as? Data,
              let str = String(data: data, encoding: .utf8),
              !str.isEmpty else {
            return nil
        }
        return str
    }

    static func delete() {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        SecItemDelete(query as CFDictionary)
    }
}

@MainActor
final class LiveActivityManager: ObservableObject {
    static let shared = LiveActivityManager()

    @Published var pushToStartTokenHex: String?
    @Published var activeActivityTokens: [String: String] = [:] // cascadeId -> push token hex
    @Published var systemActivitiesEnabled: Bool = false
    @Published var serverSynced: Bool = false
    @Published var serverAPNSConfigured: Bool?

    let deviceId: String

    private static let deviceIdStorageKey = "agy_mobile_live_activity_device_id_v1"
    private static let legacyCookieDefaultsKey = "agy_mobile_live_activity_cookies_v1"
    private static let overflowSummaryCascadeID = "__agy_overflow_summary__"
    private static let maxConcurrentCards = 5

    private var observersStarted = false
    private var pushToStartTask: Task<Void, Never>?
    private var activityUpdatesTask: Task<Void, Never>?
    private var tokenTasks: [String: Task<Void, Never>] = [:]
    private var stateTasks: [String: Task<Void, Never>] = [:]
    private var trackedActivityIdByCascade: [String: String] = [:]
    private var isSyncingActiveFromServer = false
    private var lastActiveSyncAt: Date = .distantPast
    private let noRedirectDelegate = NoRedirectSessionDelegate()

    private lazy var urlSession: URLSession = {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.timeoutIntervalForRequest = 4.0
        cfg.timeoutIntervalForResource = 6.0
        cfg.httpCookieAcceptPolicy = .never
        cfg.httpShouldSetCookies = false
        return URLSession(configuration: cfg, delegate: noRedirectDelegate, delegateQueue: nil)
    }()

    var supportsPushToStart: Bool {
        if #available(iOS 17.2, *) {
            return true
        }
        return false
    }

    private init() {
        // Clean up any legacy plaintext UserDefaults cookie cache from earlier dev builds.
        UserDefaults.standard.removeObject(forKey: Self.legacyCookieDefaultsKey)

        if let saved = UserDefaults.standard.string(forKey: Self.deviceIdStorageKey), !saved.isEmpty {
            deviceId = saved
        } else {
            let generated = UUID().uuidString.lowercased()
            UserDefaults.standard.set(generated, forKey: Self.deviceIdStorageKey)
            deviceId = generated
        }
        refreshSystemStatus()
    }

    func refreshSystemStatus() {
        #if canImport(ActivityKit)
        if #available(iOS 16.2, *) {
            systemActivitiesEnabled = ActivityAuthorizationInfo().areActivitiesEnabled
            return
        }
        #endif
        systemActivitiesEnabled = false
    }

    /// Extracts the active, non-expired `agy_session` cookie from WKWebView and
    /// stores it securely in Keychain (AfterFirstUnlock) so background URLSession
    /// requests stay authenticated across both Wi-Fi LAN and 5G public origins.
    func syncSessionCookies(from webView: WKWebView?, activeOrigin: String?) async {
        guard let webView else { return }
        let cookies = await withCheckedContinuation { (cont: CheckedContinuation<[HTTPCookie], Never>) in
            webView.configuration.websiteDataStore.httpCookieStore.getAllCookies { list in
                cont.resume(returning: list)
            }
        }
        let cfg = ServerConfig.load()
        var allowedHosts = Set<String>()
        for entry in cfg.allOrigins {
            if let host = URLComponents(string: entry.origin)?.host?.lowercased() {
                allowedHosts.insert(host)
            }
        }
        let preferredHost = activeOrigin.flatMap { URLComponents(string: $0)?.host?.lowercased() }
        if let preferredHost {
            allowedHosts.insert(preferredHost)
        }

        let now = Date()
        let validSessions = cookies.filter { c in
            guard c.name == "agy_session", !c.value.isEmpty else { return false }
            if let exp = c.expiresDate, exp <= now { return false }
            let domain = c.domain.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "."))
            return allowedHosts.contains { host in
                host == domain || host.hasSuffix("." + domain)
            }
        }

        // Prefer the cookie belonging to the currently active origin, else the longest-lived valid session.
        let picked = validSessions.first(where: { c in
            guard let preferredHost else { return false }
            let domain = c.domain.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "."))
            return preferredHost == domain || preferredHost.hasSuffix("." + domain)
        }) ?? validSessions.max(by: { ($0.expiresDate ?? .distantFuture) < ($1.expiresDate ?? .distantFuture) })

        if let picked {
            SessionCookieKeychain.save(picked.value)
        }
    }

    func clearSavedSession() {
        SessionCookieKeychain.delete()
        serverSynced = false
    }

    func startObserving() {
        refreshSystemStatus()
        guard !observersStarted else { return }
        observersStarted = true

        #if canImport(ActivityKit)
        if #available(iOS 17.2, *) {
            if let existingStart = Activity<AgentActivityAttributes>.pushToStartToken {
                let hex = existingStart.map { String(format: "%02x", $0) }.joined()
                pushToStartTokenHex = hex
                Task { await self.reportPushToStartToken(hex) }
            }
            pushToStartTask = Task { [weak self] in
                for await tokenData in Activity<AgentActivityAttributes>.pushToStartTokenUpdates {
                    guard let self else { break }
                    let hex = tokenData.map { String(format: "%02x", $0) }.joined()
                    self.pushToStartTokenHex = hex
                    await self.reportPushToStartToken(hex)
                }
            }
        }

        if #available(iOS 16.2, *) {
            reconcileExistingActivities()
            activityUpdatesTask = Task { [weak self] in
                for await activity in Activity<AgentActivityAttributes>.activityUpdates {
                    guard let self else { break }
                    self.deduplicateActivities(for: activity.attributes.cascadeId)
                }
            }
        }
        #endif
    }

    /// Deduplicates alive Live Activities (max 1 per cascadeId) and attaches observers.
    func reconcileExistingActivities() {
        refreshSystemStatus()
        #if canImport(ActivityKit)
        if #available(iOS 16.2, *) {
            deduplicateActivities(for: nil)
        }
        #endif
    }

    /// Immediately removes any ended/completed Live Activity for cascadeId when
    /// the user opens that conversation so Lock Screen stays clean.
    func dismissEndedActivity(for cascadeId: String) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        #if canImport(ActivityKit)
        if #available(iOS 16.2, *) {
            for activity in Activity<AgentActivityAttributes>.activities where activity.attributes.cascadeId == cid {
                let st = activity.content.state.status
                if activity.activityState == .ended || st == "COMPLETED" || st == "FAILED" || st == "CANCELLED" {
                    Task {
                        await activity.end(nil, dismissalPolicy: .immediate)
                    }
                }
            }
        }
        #endif
    }

    /// Ends all existing test preview cards before launching a fresh test card.
    func dismissTestActivities() {
        #if canImport(ActivityKit)
        if #available(iOS 16.2, *) {
            for activity in Activity<AgentActivityAttributes>.activities where activity.attributes.cascadeId.hasPrefix("la-test-") {
                let actId = activity.id
                let cid = activity.attributes.cascadeId
                cancelTasks(for: actId)
                if trackedActivityIdByCascade[cid] == actId {
                    trackedActivityIdByCascade.removeValue(forKey: cid)
                    activeActivityTokens.removeValue(forKey: cid)
                }
                Task {
                    await activity.end(nil, dismissalPolicy: .immediate)
                }
            }
        }
        #endif
    }

    func endAllActivities() {
        #if canImport(ActivityKit)
        if #available(iOS 16.2, *) {
            for activity in Activity<AgentActivityAttributes>.activities {
                cancelTasks(for: activity.id)
                Task {
                    await activity.end(nil, dismissalPolicy: .immediate)
                }
            }
        }
        #endif
        trackedActivityIdByCascade.removeAll()
        activeActivityTokens.removeAll()
    }

    /// Pushes all currently known tokens (Push-to-Start + every alive activity token)
    /// to the server using background-safe native URLSession.
    func syncAllTokensToServer() async {
        let cfg = ServerConfig.load()
        guard cfg.liveActivityEnabled else {
            await reportUnregister(cascadeId: nil, disableAll: true)
            return
        }
        if let startTok = pushToStartTokenHex, !startTok.isEmpty {
            await reportPushToStartToken(startTok)
        }
        for (cid, actTok) in activeActivityTokens where !actTok.isEmpty {
            await reportActivityUpdateToken(cascadeId: cid, tokenHex: actTok)
        }
    }

    func sendTestLiveActivityNative() async -> (ok: Bool, message: String) {
        dismissTestActivities()
        await syncAllTokensToServer()
        let payload: [String: Any] = ["deviceId": deviceId]
        let res = await postJSON(path: "/__agy/api/push/apns/live-activity/test", body: payload)
        if res.ok {
            return (true, "已发送测试卡片，切回桌面或锁屏即可看到灵动岛与实时状态")
        }
        if let err = res.error, !err.isEmpty {
            return (false, err)
        }
        return (false, "发送失败，请确认已开启「实时活动」并完成登录")
    }

    func reportDisableDevice() async {
        serverSynced = false
        await reportUnregister(cascadeId: nil, disableAll: true)
    }

    /// Queries the server for currently active conversations and locally starts or
    /// updates Live Activities while the app is foregrounded or transitioning to
    /// lock/background (where iOS ignores APNs Push-to-Start).
    func syncActiveActivitiesFromServer(force: Bool = false) async {
        let cfg = ServerConfig.load()
        guard cfg.liveActivityEnabled else { return }
        refreshSystemStatus()
        guard systemActivitiesEnabled else { return }
        if isSyncingActiveFromServer { return }
        if !force && Date().timeIntervalSince(lastActiveSyncAt) < 2.0 { return }
        isSyncingActiveFromServer = true
        lastActiveSyncAt = Date()
        defer { isSyncingActiveFromServer = false }

        await withBackgroundAssertion("agy.la.syncActive") {
            guard let items = await fetchActiveSnapshots() else { return }
            #if canImport(ActivityKit)
            if #available(iOS 16.2, *) {
                await reconcileWithServerSnapshots(items)
            }
            #endif
        }
    }

    private struct ActiveSnapshotItem: Decodable {
        let cascadeId: String
        #if canImport(ActivityKit)
        @available(iOS 16.2, *)
        var decodedState: AgentActivityAttributes.ContentState? {
            try? JSONDecoder().decode(AgentActivityAttributes.ContentState.self, from: rawStateData)
        }
        #endif
        let rawStateData: Data

        enum CodingKeys: String, CodingKey {
            case cascadeId
            case state
        }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            cascadeId = try c.decode(String.self, forKey: .cascadeId)
            let anyObj = try c.decode(AnyCodableBox.self, forKey: .state)
            rawStateData = (try? JSONSerialization.data(withJSONObject: anyObj.value)) ?? Data()
        }
    }

    private struct AnyCodableBox: Decodable {
        let value: Any

        init(from decoder: Decoder) throws {
            let c = try decoder.singleValueContainer()
            if c.decodeNil() {
                value = NSNull()
            } else if let b = try? c.decode(Bool.self) {
                value = b
            } else if let i = try? c.decode(Int.self) {
                value = i
            } else if let d = try? c.decode(Double.self) {
                value = d
            } else if let s = try? c.decode(String.self) {
                value = s
            } else if let arr = try? c.decode([AnyCodableBox].self) {
                value = arr.map { $0.value }
            } else if let dict = try? c.decode([String: AnyCodableBox].self) {
                value = dict.mapValues { $0.value }
            } else {
                value = NSNull()
            }
        }
    }

    #if canImport(ActivityKit)
    @available(iOS 16.2, *)
    private func reconcileWithServerSnapshots(_ items: [ActiveSnapshotItem]) async {
        deduplicateActivities(for: nil)

        var aliveByCascade: [String: Activity<AgentActivityAttributes>] = [:]
        for act in Activity<AgentActivityAttributes>.activities where isAlive(act.activityState) {
            aliveByCascade[act.attributes.cascadeId] = act
        }

        let serverActiveIds = Set(items.map { $0.cascadeId })
        let serverInOverflowMode = serverActiveIds.contains(Self.overflowSummaryCascadeID)
        for (cid, act) in aliveByCascade where !cid.hasPrefix("la-test-") && !serverActiveIds.contains(cid) {
            if cid == Self.overflowSummaryCascadeID || serverInOverflowMode {
                // Summary card dismissed (exited overflow mode) or card demoted into the overflow summary:
                // dismiss immediately without leaving a misleading "COMPLETED" retained card.
                await act.end(nil, dismissalPolicy: .immediate)
            } else {
                let st = act.content.state.status
                if st == "RUNNING" || st == "WAITING_APPROVAL" {
                    let doneState = AgentActivityAttributes.ContentState(
                        conversationTitle: act.content.state.conversationTitle,
                        status: "COMPLETED",
                        stepCount: act.content.state.stepCount,
                        latestAction: "任务已完成，轻点查看结果",
                        hasPendingAction: false,
                        lastUpdated: Date()
                    )
                    await act.end(.init(state: doneState, staleDate: nil), dismissalPolicy: .after(Date().addingTimeInterval(600)))
                }
            }
            aliveByCascade.removeValue(forKey: cid)
        }

        // Collect retained .ended cards oldest-first so incoming active runs can
        // immediately reclaim iOS per-app Live Activity slots (~5 max).
        var retainedEnded = Activity<AgentActivityAttributes>.activities
            .filter { $0.activityState == .ended }
            .sorted { $0.content.state.lastUpdated < $1.content.state.lastUpdated }

        var currentAliveCount = aliveByCascade.count
        for item in items {
            guard !item.cascadeId.isEmpty, let state = item.decodedState else { continue }
            let staleDate = Date().addingTimeInterval(30 * 60)
            if let existing = aliveByCascade[item.cascadeId] {
                Task {
                    await existing.update(.init(state: state, staleDate: staleDate))
                }
                attachObservers(to: existing)
                continue
            }
            guard currentAliveCount < Self.maxConcurrentCards else { continue }

            // Evict oldest retained completed cards if total cards would hit iOS's per-app limit.
            while currentAliveCount + retainedEnded.count >= Self.maxConcurrentCards, !retainedEnded.isEmpty {
                let oldest = retainedEnded.removeFirst()
                await oldest.end(nil, dismissalPolicy: .immediate)
            }
            // Also dismiss any retained ended card for this exact cascade before starting a fresh run.
            if let sameIdx = retainedEnded.firstIndex(where: { $0.attributes.cascadeId == item.cascadeId }) {
                let oldSame = retainedEnded.remove(at: sameIdx)
                await oldSame.end(nil, dismissalPolicy: .immediate)
            }

            let title = state.conversationTitle.isEmpty ? "Antigravity Agent" : state.conversationTitle
            let attrs = AgentActivityAttributes(conversationTitle: title, cascadeId: item.cascadeId)
            do {
                let created = try Activity.request(
                    attributes: attrs,
                    content: .init(state: state, staleDate: staleDate),
                    pushType: .token
                )
                currentAliveCount += 1
                trackedActivityIdByCascade[item.cascadeId] = created.id
                attachObservers(to: created)
            } catch {
                // Visibility error when already fully backgrounded is expected; APNs Push-to-Start covers that case.
            }
        }
    }
    #endif

    private func fetchActiveSnapshots() async -> [ActiveSnapshotItem]? {
        let origins = candidateOrigins()
        guard !origins.isEmpty else { return nil }
        let sessionValue = SessionCookieKeychain.load()

        for entry in origins {
            let origin = entry.origin
            guard let url = URL(string: origin + "/__agy/api/push/apns/live-activity/active") else { continue }
            let isHTTPS = url.scheme?.lowercased() == "https"
            if !isHTTPS && !entry.isLAN { continue }

            var req = URLRequest(url: url)
            req.httpMethod = "GET"
            req.timeoutInterval = entry.isLAN ? 1.3 : 3.5
            req.setValue("application/json", forHTTPHeaderField: "Accept")
            if let sessionValue, !sessionValue.isEmpty {
                req.setValue("agy_session=\(sessionValue)", forHTTPHeaderField: "Cookie")
            }

            do {
                let (data, resp) = try await urlSession.data(for: req)
                guard let httpResp = resp as? HTTPURLResponse, (200..<300).contains(httpResp.statusCode) else {
                    continue
                }
                struct ActiveResponse: Decodable {
                    let ok: Bool?
                    let activities: [ActiveSnapshotItem]?
                }
                if let parsed = try? JSONDecoder().decode(ActiveResponse.self, from: data), parsed.ok == true {
                    return parsed.activities ?? []
                }
            } catch {
                continue
            }
        }
        return nil
    }

    // MARK: - ActivityKit Deduplication & Observers

    #if canImport(ActivityKit)
    @available(iOS 16.2, *)
    private func isAlive(_ state: ActivityState) -> Bool {
        state == .active || state == .stale
    }

    @available(iOS 16.2, *)
    private func rankActivity(_ lhs: Activity<AgentActivityAttributes>, _ rhs: Activity<AgentActivityAttributes>) -> Bool {
        if (lhs.activityState == .active) != (rhs.activityState == .active) {
            return lhs.activityState == .active
        }
        if lhs.content.state.lastUpdated != rhs.content.state.lastUpdated {
            return lhs.content.state.lastUpdated > rhs.content.state.lastUpdated
        }
        if lhs.content.state.stepCount != rhs.content.state.stepCount {
            return lhs.content.state.stepCount > rhs.content.state.stepCount
        }
        return (lhs.pushToken != nil) && (rhs.pushToken == nil)
    }

    @available(iOS 16.2, *)
    private func deduplicateActivities(for targetCascadeId: String?) {
        let allAlive = Activity<AgentActivityAttributes>.activities.filter { act in
            guard isAlive(act.activityState) else { return false }
            if let targetCascadeId {
                return act.attributes.cascadeId == targetCascadeId
            }
            return true
        }

        if targetCascadeId == nil {
            let aliveCids = Set(allAlive.map { $0.attributes.cascadeId })
            for cid in Array(trackedActivityIdByCascade.keys) where !aliveCids.contains(cid) {
                if let oldId = trackedActivityIdByCascade.removeValue(forKey: cid) {
                    cancelTasks(for: oldId)
                }
                activeActivityTokens.removeValue(forKey: cid)
            }
        }

        let grouped = Dictionary(grouping: allAlive, by: { $0.attributes.cascadeId })
        for (cid, group) in grouped {
            let sorted = group.sorted(by: rankActivity)
            guard let winner = sorted.first else { continue }
            trackedActivityIdByCascade[cid] = winner.id
            attachObservers(to: winner)

            for duplicate in sorted.dropFirst() {
                cancelTasks(for: duplicate.id)
                Task {
                    await duplicate.end(nil, dismissalPolicy: .immediate)
                }
            }
            // Dismiss any retained .ended cards for the same conversation once a fresh run starts.
            for staleEnded in Activity<AgentActivityAttributes>.activities
                where staleEnded.attributes.cascadeId == cid && staleEnded.activityState == .ended && staleEnded.id != winner.id {
                Task {
                    await staleEnded.end(nil, dismissalPolicy: .immediate)
                }
            }
        }

        // Also keep at most 1 retained .ended card per conversation when no active run exists,
        // and trim oldest retained .ended cards so total (alive + retained) stays within maxConcurrentCards.
        let endedByCascade = Dictionary(
            grouping: Activity<AgentActivityAttributes>.activities.filter { act in
                guard act.activityState == .ended else { return false }
                if let targetCascadeId { return act.attributes.cascadeId == targetCascadeId }
                return true
            },
            by: { $0.attributes.cascadeId }
        )
        var keptEnded: [Activity<AgentActivityAttributes>] = []
        for (cid, endedGroup) in endedByCascade {
            if grouped[cid] != nil { continue }
            let sortedEnded = endedGroup.sorted(by: rankActivity)
            if let newest = sortedEnded.first {
                keptEnded.append(newest)
            }
            for older in sortedEnded.dropFirst() {
                Task {
                    await older.end(nil, dismissalPolicy: .immediate)
                }
            }
        }

        if targetCascadeId == nil {
            let aliveCount = grouped.count
            let allowedEnded = max(0, Self.maxConcurrentCards - aliveCount)
            if keptEnded.count > allowedEnded {
                let sortedByRecent = keptEnded.sorted { $0.content.state.lastUpdated > $1.content.state.lastUpdated }
                for overflow in sortedByRecent.dropFirst(allowedEnded) {
                    Task {
                        await overflow.end(nil, dismissalPolicy: .immediate)
                    }
                }
            }
        }
    }

    @available(iOS 16.2, *)
    private func attachObservers(to activity: Activity<AgentActivityAttributes>) {
        let activityId = activity.id
        let cid = activity.attributes.cascadeId
        if !isAlive(activity.activityState) {
            handleEnded(activityId: activityId, cascadeId: cid)
            return
        }

        if let existingToken = activity.pushToken {
            let hex = existingToken.map { String(format: "%02x", $0) }.joined()
            if activeActivityTokens[cid] != hex {
                activeActivityTokens[cid] = hex
                Task { await self.reportActivityUpdateToken(cascadeId: cid, tokenHex: hex) }
            }
        }

        if tokenTasks[activityId] == nil {
            tokenTasks[activityId] = Task { [weak self] in
                for await tokenData in activity.pushTokenUpdates {
                    guard let self else { break }
                    guard self.trackedActivityIdByCascade[cid] == activityId else { continue }
                    let hex = tokenData.map { String(format: "%02x", $0) }.joined()
                    self.activeActivityTokens[cid] = hex
                    await self.reportActivityUpdateToken(cascadeId: cid, tokenHex: hex)
                }
                self?.tokenTasks.removeValue(forKey: activityId)
            }
        }

        if stateTasks[activityId] == nil {
            stateTasks[activityId] = Task { [weak self] in
                for await nextState in activity.activityStateUpdates {
                    if nextState == .ended || nextState == .dismissed {
                        self?.handleEnded(activityId: activityId, cascadeId: cid)
                        break
                    }
                }
                self?.stateTasks.removeValue(forKey: activityId)
            }
        }
    }
    #endif

    private func cancelTasks(for activityId: String) {
        tokenTasks[activityId]?.cancel()
        tokenTasks.removeValue(forKey: activityId)
        stateTasks[activityId]?.cancel()
        stateTasks.removeValue(forKey: activityId)
    }

    private func handleEnded(activityId: String, cascadeId: String) {
        cancelTasks(for: activityId)
        guard trackedActivityIdByCascade[cascadeId] == activityId else { return }

        #if canImport(ActivityKit)
        if #available(iOS 16.2, *) {
            if let replacement = Activity<AgentActivityAttributes>.activities
                .filter({ isAlive($0.activityState) && $0.attributes.cascadeId == cascadeId && $0.id != activityId })
                .sorted(by: rankActivity)
                .first {
                trackedActivityIdByCascade[cascadeId] = replacement.id
                attachObservers(to: replacement)
                return
            }
        }
        #endif

        trackedActivityIdByCascade.removeValue(forKey: cascadeId)
        if activeActivityTokens.removeValue(forKey: cascadeId) != nil {
            Task {
                await self.reportUnregister(cascadeId: cascadeId, disableAll: false)
            }
        }
    }

    // MARK: - Native Background-Safe URLSession Transport

    private func candidateOrigins() -> [(origin: String, isLAN: Bool)] {
        let cfg = ServerConfig.load()
        var ordered: [(String, Bool)] = []
        var seen = Set<String>()
        func add(_ raw: String?, isLAN: Bool) {
            guard let raw, let norm = ServerConfig.normalizeOrigin(raw), !seen.contains(norm) else { return }
            seen.insert(norm)
            ordered.append((norm, isLAN))
        }
        if let last = cfg.lastActiveOrigin {
            add(last, isLAN: cfg.routeKind(for: last) == .lan)
        }
        if cfg.preferLAN {
            for lan in cfg.lanURLs { add(lan, isLAN: true) }
            add(cfg.publicURL, isLAN: false)
        } else {
            add(cfg.publicURL, isLAN: false)
            for lan in cfg.lanURLs { add(lan, isLAN: true) }
        }
        return ordered
    }

    private func withBackgroundAssertion<T>(_ name: String, operation: () async -> T) async -> T {
        var bgTask: UIBackgroundTaskIdentifier = .invalid
        bgTask = UIApplication.shared.beginBackgroundTask(withName: name) {
            if bgTask != .invalid {
                UIApplication.shared.endBackgroundTask(bgTask)
                bgTask = .invalid
            }
        }
        defer {
            if bgTask != .invalid {
                UIApplication.shared.endBackgroundTask(bgTask)
                bgTask = .invalid
            }
        }
        return await operation()
    }

    private func reportPushToStartToken(_ tokenHex: String) async {
        let cfg = ServerConfig.load()
        guard cfg.liveActivityEnabled, !tokenHex.isEmpty else { return }
        await withBackgroundAssertion("agy.la.startToken") {
            let payload: [String: Any] = [
                "deviceId": deviceId,
                "pushToStartToken": tokenHex,
                "sandbox": PushCoordinator.shared.isSandbox,
                "label": UIDevice.current.name,
                "enabled": true,
            ]
            let res = await postJSON(path: "/__agy/api/push/apns/live-activity/register", body: payload)
            serverSynced = res.ok
            if let configured = res.apnsConfigured {
                serverAPNSConfigured = configured
            }
        }
    }

    private func reportActivityUpdateToken(cascadeId: String, tokenHex: String) async {
        let cfg = ServerConfig.load()
        guard cfg.liveActivityEnabled, !cascadeId.isEmpty, !tokenHex.isEmpty else { return }
        await withBackgroundAssertion("agy.la.updateToken") {
            let payload: [String: Any] = [
                "deviceId": deviceId,
                "cascadeId": cascadeId,
                "activityToken": tokenHex,
                "sandbox": PushCoordinator.shared.isSandbox,
                "label": UIDevice.current.name,
            ]
            _ = await postJSON(path: "/__agy/api/push/apns/live-activity/register", body: payload)
        }
    }

    private func reportUnregister(cascadeId: String?, disableAll: Bool) async {
        await withBackgroundAssertion("agy.la.unregister") {
            let payload: [String: Any] = [
                "deviceId": deviceId,
                "cascadeId": cascadeId ?? "",
                "disableAll": disableAll,
            ]
            _ = await postJSON(path: "/__agy/api/push/apns/live-activity/unregister", body: payload)
        }
    }

    private func postJSON(path: String, body: [String: Any]) async -> (ok: Bool, apnsConfigured: Bool?, error: String?) {
        guard let bodyData = try? JSONSerialization.data(withJSONObject: body) else {
            return (false, nil, "参数序列化失败")
        }
        let origins = candidateOrigins()
        guard !origins.isEmpty else {
            return (false, nil, "尚未配置服务器地址")
        }
        let sessionValue = SessionCookieKeychain.load()

        var lastError: String?
        for entry in origins {
            let origin = entry.origin
            guard let url = URL(string: origin + path) else { continue }
            let isHTTPS = url.scheme?.lowercased() == "https"
            // Never transmit session cookies over plaintext public HTTP.
            if !isHTTPS && !entry.isLAN {
                continue
            }

            var req = URLRequest(url: url)
            req.httpMethod = "POST"
            req.httpBody = bodyData
            // Keep LAN timeout tight (1.3s) so cellular background wakeups quickly fall back to public URL.
            req.timeoutInterval = entry.isLAN ? 1.3 : 4.0
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.setValue("application/json", forHTTPHeaderField: "Accept")
            // Omit Origin header for native non-browser URLSession requests so reverse-proxy
            // host/port rewrites never trigger browser CSRF Origin mismatches.
            if let sessionValue, !sessionValue.isEmpty {
                req.setValue("agy_session=\(sessionValue)", forHTTPHeaderField: "Cookie")
            }

            do {
                let (data, resp) = try await urlSession.data(for: req)
                guard let httpResp = resp as? HTTPURLResponse else { continue }
                // Reject redirects (3xx) and non-2xx responses.
                if (200..<300).contains(httpResp.statusCode) {
                    guard let dict = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                          let ok = dict["ok"] as? Bool else {
                        lastError = "服务端返回了无效响应"
                        continue
                    }
                    let configured = dict["apnsConfigured"] as? Bool
                    let err = (dict["error"] as? String).flatMap { $0.isEmpty ? nil : $0 }
                    if ok {
                        return (true, configured, nil)
                    }
                    lastError = err ?? "请求未通过"
                    continue
                }
                if let dict = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                   let err = dict["error"] as? String, !err.isEmpty {
                    lastError = err
                } else if httpResp.statusCode == 401 {
                    lastError = "登录态已过期，请重新打开 App 登录"
                }
                // On definitive 4xx (other than 401/403), stop retrying other routes.
                if (400..<500).contains(httpResp.statusCode) && httpResp.statusCode != 401 && httpResp.statusCode != 403 {
                    return (false, nil, lastError)
                }
            } catch {
                lastError = error.localizedDescription
            }
        }
        return (false, nil, lastError)
    }
}
