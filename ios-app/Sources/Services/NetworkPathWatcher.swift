import Foundation
import Network

/// Watches system network transitions (Wi-Fi <-> Cellular, interface changes)
/// and emits debounced change callbacks while skipping the initial launch event.
final class NetworkPathWatcher: @unchecked Sendable {
    var onPathChanged: (@Sendable (Bool) -> Void)?

    private let queue = DispatchQueue(label: "com.antigravity.networkpath")
    private let lock = NSLock()
    private var _isCellularOnly = false
    private var monitor: NWPathMonitor?
    private var hasInitialFingerprint = false
    private var lastFingerprint = ""
    private var debounceWork: DispatchWorkItem?
    private var isStarted = false

    var cellularOnly: Bool {
        lock.withLock { _isCellularOnly }
    }

    func start() {
        queue.async { [weak self] in
            guard let self, !self.isStarted else { return }
            self.isStarted = true
            let m = NWPathMonitor()
            m.pathUpdateHandler = { [weak self] path in
                self?.handle(path)
            }
            self.monitor = m
            m.start(queue: self.queue)
        }
    }

    func stop() {
        queue.async { [weak self] in
            guard let self else { return }
            self.debounceWork?.cancel()
            self.debounceWork = nil
            self.monitor?.cancel()
            self.monitor = nil
            self.isStarted = false
            self.hasInitialFingerprint = false
            self.lastFingerprint = ""
        }
    }

    private func handle(_ path: NWPath) {
        let ifaces = path.availableInterfaces
            .map { "\($0.name):\($0.type)" }
            .sorted()
            .joined(separator: ",")
        let fingerprint = "\(path.status)|wifi:\(path.usesInterfaceType(.wifi))|cell:\(path.usesInterfaceType(.cellular))|wired:\(path.usesInterfaceType(.wiredEthernet))|ifaces:\(ifaces)"
        let satisfied = path.status == .satisfied
        let onlyCell = satisfied
            && path.usesInterfaceType(.cellular)
            && !path.usesInterfaceType(.wifi)
            && !path.usesInterfaceType(.wiredEthernet)
        lock.withLock {
            _isCellularOnly = onlyCell
        }

        if !hasInitialFingerprint {
            hasInitialFingerprint = true
            lastFingerprint = fingerprint
            return
        }
        guard fingerprint != lastFingerprint else { return }
        lastFingerprint = fingerprint

        debounceWork?.cancel()
        let work = DispatchWorkItem { [weak self] in
            self?.onPathChanged?(satisfied)
        }
        debounceWork = work
        queue.asyncAfter(deadline: .now() + 0.35, execute: work)
    }

    deinit {
        monitor?.cancel()
    }
}
