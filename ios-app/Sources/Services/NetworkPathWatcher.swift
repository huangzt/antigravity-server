import Foundation
import Network

/// Watches system network transitions (Wi-Fi <-> Cellular, Wi-Fi A <-> B, VPN/interface changes)
/// and emits debounced change callbacks while exposing the latest interface fingerprint.
final class NetworkPathWatcher: @unchecked Sendable {
    var onPathChanged: (@Sendable (_ isSatisfied: Bool, _ fingerprint: String, _ didChangeInterface: Bool) -> Void)?

    private let queue = DispatchQueue(label: "com.antigravity.networkpath")
    private let lock = NSLock()
    private var _isCellularOnly = false
    private var _isSatisfied = true
    private var _currentFingerprint = ""
    private var monitor: NWPathMonitor?
    private var hasInitialFingerprint = false
    private var lastFingerprint = ""
    private var debounceWork: DispatchWorkItem?
    private var isStarted = false

    var cellularOnly: Bool {
        lock.withLock { _isCellularOnly }
    }

    var isSatisfied: Bool {
        lock.withLock { _isSatisfied }
    }

    var currentFingerprint: String {
        lock.withLock { _currentFingerprint }
    }

    /// Synchronously reads the live `NWPathMonitor.currentPath` so foreground wake
    /// immediately sees Wi-Fi <-> 5G changes that occurred while iOS suspended the app,
    /// without waiting for the asynchronous `pathUpdateHandler` + 350ms debounce.
    @discardableResult
    func refreshCurrentPathSync() -> (isSatisfied: Bool, cellularOnly: Bool, fingerprint: String) {
        let livePath = lock.withLock { monitor?.currentPath }
        guard let livePath else {
            return lock.withLock { (_isSatisfied, _isCellularOnly, _currentFingerprint) }
        }
        let parsed = Self.parse(livePath)
        lock.withLock {
            _isCellularOnly = parsed.cellularOnly
            _isSatisfied = parsed.isSatisfied
            _currentFingerprint = parsed.fingerprint
            hasInitialFingerprint = true
            lastFingerprint = parsed.fingerprint
        }
        return parsed
    }

    func start() {
        queue.async { [weak self] in
            guard let self else { return }
            let shouldStart = self.lock.withLock { () -> Bool in
                if self.isStarted { return false }
                self.isStarted = true
                return true
            }
            guard shouldStart else { return }
            let m = NWPathMonitor()
            m.pathUpdateHandler = { [weak self] path in
                self?.handle(path)
            }
            self.lock.withLock {
                self.monitor = m
            }
            m.start(queue: self.queue)
        }
    }

    func stop() {
        queue.async { [weak self] in
            guard let self else { return }
            self.debounceWork?.cancel()
            self.debounceWork = nil
            let m = self.lock.withLock { () -> NWPathMonitor? in
                let cur = self.monitor
                self.monitor = nil
                self.isStarted = false
                self.hasInitialFingerprint = false
                self.lastFingerprint = ""
                return cur
            }
            m?.cancel()
        }
    }

    private static func parse(_ path: NWPath) -> (isSatisfied: Bool, cellularOnly: Bool, fingerprint: String) {
        let ifaces = path.availableInterfaces
            .map { "\($0.name):\($0.type)" }
            .sorted()
            .joined(separator: ",")
        let gateways = path.gateways
            .map { $0.debugDescription }
            .sorted()
            .joined(separator: ",")
        let fingerprint = "\(path.status)|wifi:\(path.usesInterfaceType(.wifi))|cell:\(path.usesInterfaceType(.cellular))|wired:\(path.usesInterfaceType(.wiredEthernet))|other:\(path.usesInterfaceType(.other))|ifaces:\(ifaces)|gw:\(gateways)"
        let satisfied = path.status == .satisfied
        let onlyCell = satisfied
            && path.usesInterfaceType(.cellular)
            && !path.usesInterfaceType(.wifi)
            && !path.usesInterfaceType(.wiredEthernet)
        return (satisfied, onlyCell, fingerprint)
    }

    private func handle(_ path: NWPath) {
        let parsed = Self.parse(path)
        let shouldEmit: Bool = lock.withLock {
            _isCellularOnly = parsed.cellularOnly
            _isSatisfied = parsed.isSatisfied
            _currentFingerprint = parsed.fingerprint
            if !hasInitialFingerprint {
                hasInitialFingerprint = true
                lastFingerprint = parsed.fingerprint
                return false
            }
            guard parsed.fingerprint != lastFingerprint else { return false }
            lastFingerprint = parsed.fingerprint
            return true
        }
        guard shouldEmit else { return }

        debounceWork?.cancel()
        let work = DispatchWorkItem { [weak self] in
            self?.onPathChanged?(parsed.isSatisfied, parsed.fingerprint, true)
        }
        debounceWork = work
        queue.asyncAfter(deadline: .now() + 0.35, execute: work)
    }

    deinit {
        monitor?.cancel()
    }
}
