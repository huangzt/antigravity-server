import Foundation
import Network
import Security

private final class OnceContinuation<T: Sendable, E: Error>: @unchecked Sendable {
    private let lock = NSLock()
    private var continuation: CheckedContinuation<T, E>?

    init(_ continuation: CheckedContinuation<T, E>) {
        self.continuation = continuation
    }

    func resume(returning value: T) {
        let cont: CheckedContinuation<T, E>? = lock.withLock {
            let c = continuation
            continuation = nil
            return c
        }
        cont?.resume(returning: value)
    }

    func resume(throwing error: E) {
        let cont: CheckedContinuation<T, E>? = lock.withLock {
            let c = continuation
            continuation = nil
            return c
        }
        cont?.resume(throwing: error)
    }
}

private struct ParsedHTTPRequest {
    let method: String
    let target: String
    let pathOnly: String
    let httpVersion: String
    let headers: [(name: String, value: String)]
    let leftover: Data

    func header(_ name: String) -> String? {
        headers.first(where: { $0.name.caseInsensitiveCompare(name) == .orderedSame })?.value
    }

    func headerValues(_ name: String) -> [String] {
        headers.filter { $0.name.caseInsensitiveCompare(name) == .orderedSame }.map(\.value)
    }

    var isWebSocketUpgrade: Bool {
        for val in headerValues("Upgrade") {
            let parts = val.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces).lowercased() }
            if parts.contains("websocket") {
                return true
            }
        }
        return false
    }

    var isSidecarCapabilityRequest: Bool {
        pathOnly.hasPrefix("/__agy/sidecar/") && pathOnly.contains("/~s/")
    }

    var wantsConnectionClose: Bool {
        let conn = header("Connection")?.lowercased() ?? ""
        if conn.contains("close") { return true }
        if httpVersion == "HTTP/1.0" && !conn.contains("keep-alive") { return true }
        return false
    }

    var isChunkedBody: Bool {
        guard let te = header("Transfer-Encoding")?.lowercased() else { return false }
        return te.contains("chunked")
    }

    var contentLength: Int {
        guard let raw = header("Content-Length")?.trimmingCharacters(in: .whitespaces),
              let n = Int(raw), n > 0 else { return 0 }
        return n
    }
}

private final class BufferedNWReader: @unchecked Sendable {
    private let connection: NWConnection
    private var buffer = Data()
    private var eof = false

    init(connection: NWConnection, initialBuffer: Data = Data()) {
        self.connection = connection
        self.buffer = initialBuffer
    }

    func readHeaders(maxBytes: Int = 65_536) async throws -> (headerData: Data, leftover: Data)? {
        let marker = Data("\r\n\r\n".utf8)
        while true {
            if let range = buffer.range(of: marker) {
                let headerData = buffer.subdata(in: buffer.startIndex..<range.lowerBound)
                let leftover = buffer.subdata(in: range.upperBound..<buffer.endIndex)
                // Keep leftover bytes in buffer so readExact / readChunkedBody consume them.
                buffer = leftover
                return (headerData, leftover)
            }
            if buffer.count >= maxBytes {
                throw LocalGatewayError.headerTooLarge
            }
            if eof {
                return nil
            }
            let chunk = try await receiveChunk(max: 16_384)
            if let data = chunk.data, !data.isEmpty {
                buffer.append(data)
            }
            if chunk.isComplete {
                eof = true
            }
            if chunk.isComplete && (chunk.data == nil || chunk.data!.isEmpty) && buffer.range(of: marker) == nil {
                return nil
            }
        }
    }

    func drainRemainingBuffer() -> Data {
        let rem = buffer
        buffer = Data()
        return rem
    }

    func readExact(count: Int, maxBytes: Int = 100 * 1024 * 1024) async throws -> Data {
        guard count > 0 else { return Data() }
        guard count <= maxBytes else { throw LocalGatewayError.bodyTooLarge }
        var out = Data()
        out.reserveCapacity(min(count, 1_048_576))
        if !buffer.isEmpty {
            let take = min(count, buffer.count)
            out.append(buffer.subdata(in: buffer.startIndex..<buffer.index(buffer.startIndex, offsetBy: take)))
            buffer.removeFirst(take)
        }
        while out.count < count {
            if eof {
                throw LocalGatewayError.unexpectedEOF
            }
            let need = min(65_536, count - out.count)
            let chunk = try await receiveChunk(max: need)
            if let data = chunk.data, !data.isEmpty {
                out.append(data)
            }
            if chunk.isComplete {
                eof = true
            }
        }
        return out
    }

    func readChunkedBody(maxBytes: Int = 100 * 1024 * 1024) async throws -> Data {
        var result = Data()
        let crlf = Data("\r\n".utf8)
        while true {
            let sizeLineData = try await readUntil(marker: crlf, maxBytes: 1024)
            guard let sizeLine = String(data: sizeLineData, encoding: .ascii) else {
                throw LocalGatewayError.malformedRequest
            }
            let hexToken = sizeLine.split(separator: ";", maxSplits: 1).first.map {
                $0.trimmingCharacters(in: .whitespaces)
            } ?? ""
            guard let chunkSize = Int(hexToken, radix: 16), chunkSize >= 0 else {
                throw LocalGatewayError.malformedRequest
            }
            if chunkSize == 0 {
                // Consume trailing headers up to empty line.
                while true {
                    let line = try await readUntil(marker: crlf, maxBytes: 8192)
                    if line.isEmpty { break }
                }
                return result
            }
            guard result.count + chunkSize <= maxBytes else {
                throw LocalGatewayError.bodyTooLarge
            }
            let chunkData = try await readExact(count: chunkSize, maxBytes: maxBytes)
            result.append(chunkData)
            let trailing = try await readExact(count: 2, maxBytes: 4)
            guard trailing == crlf else {
                throw LocalGatewayError.malformedRequest
            }
        }
    }

    private func readUntil(marker: Data, maxBytes: Int) async throws -> Data {
        while true {
            if let range = buffer.range(of: marker) {
                let line = buffer.subdata(in: buffer.startIndex..<range.lowerBound)
                buffer.removeSubrange(buffer.startIndex..<range.upperBound)
                return line
            }
            if buffer.count > maxBytes {
                throw LocalGatewayError.malformedRequest
            }
            if eof {
                throw LocalGatewayError.unexpectedEOF
            }
            let chunk = try await receiveChunk(max: 4096)
            if let data = chunk.data, !data.isEmpty {
                buffer.append(data)
            }
            if chunk.isComplete {
                eof = true
            }
        }
    }

    private func receiveChunk(max: Int) async throws -> (data: Data?, isComplete: Bool) {
        try await withCheckedThrowingContinuation { cont in
            let once = OnceContinuation<(data: Data?, isComplete: Bool), Error>(cont)
            connection.receive(minimumIncompleteLength: 1, maximumLength: max) { content, _, isComplete, error in
                if let error {
                    once.resume(throwing: error)
                } else {
                    once.resume(returning: (content, isComplete))
                }
            }
        }
    }
}

enum LocalGatewayError: Error {
    case invalidPort
    case headerTooLarge
    case bodyTooLarge
    case unexpectedEOF
    case malformedRequest
    case upstreamTimeout
    case invalidUpstream
}

private final class ProxyTaskContext: @unchecked Sendable {
    let clientConnection: NWConnection
    let method: String
    let pathAndQuery: String
    let pathOnly: String
    let upstreamOrigin: String
    let upstreamURL: URL
    let isSidecar: Bool
    let closeAfter: Bool
    let isCacheableCandidate: Bool
    let trackFirstLiveHTML: Bool
    let startedAt = Date()
    let completion: OnceContinuation<Bool, Never> // returns true if keep-alive can continue

    private let flagLock = NSLock()
    private var _cancelledByRouteSwitch = false
    var statusCode: Int = 0
    var contentType: String = ""
    var bodyAllowed: Bool = true
    var writeThroughBuffer: Data?
    var liveHTMLProbeBuffer: Data?
    var headersSent = false

    var cancelledByRouteSwitch: Bool {
        flagLock.withLock { _cancelledByRouteSwitch }
    }

    func markCancelledByRouteSwitch() {
        flagLock.withLock { _cancelledByRouteSwitch = true }
    }

    init(
        clientConnection: NWConnection,
        method: String,
        pathAndQuery: String,
        pathOnly: String,
        upstreamOrigin: String,
        upstreamURL: URL,
        isSidecar: Bool,
        closeAfter: Bool,
        isCacheableCandidate: Bool,
        trackFirstLiveHTML: Bool,
        completion: OnceContinuation<Bool, Never>
    ) {
        self.clientConnection = clientConnection
        self.method = method
        self.pathAndQuery = pathAndQuery
        self.pathOnly = pathOnly
        self.upstreamOrigin = upstreamOrigin
        self.upstreamURL = upstreamURL
        self.isSidecar = isSidecar
        self.closeAfter = closeAfter
        self.isCacheableCandidate = isCacheableCandidate
        self.trackFirstLiveHTML = trackFirstLiveHTML
        self.completion = completion
    }
}

private final class WebSocketTunnelPair: @unchecked Sendable {
    let client: NWConnection
    let upstream: NWConnection
    private let lock = NSLock()
    private var viabilityWork: DispatchWorkItem?
    private var closed = false

    init(client: NWConnection, upstream: NWConnection) {
        self.client = client
        self.upstream = upstream
    }

    var isClosed: Bool {
        lock.withLock { closed }
    }

    func setViabilityWork(_ work: DispatchWorkItem?) {
        let prev: DispatchWorkItem? = lock.withLock {
            let old = viabilityWork
            if closed {
                viabilityWork = nil
                work?.cancel()
            } else {
                viabilityWork = work
            }
            return old
        }
        prev?.cancel()
    }

    func cancel() {
        let work: DispatchWorkItem? = lock.withLock {
            guard !closed else { return nil }
            closed = true
            let w = viabilityWork
            viabilityWork = nil
            return w
        }
        work?.cancel()
        upstream.viabilityUpdateHandler = nil
        upstream.stateUpdateHandler = nil
        client.cancel()
        upstream.cancel()
    }
}

/// Embedded loopback HTTP/1.1 + raw byte-stream WebSocket proxy bound strictly
/// to `127.0.0.1`. Serves cached offline frontend assets directly from disk and
/// transparently tunnels dynamic traffic to the active LAN or public upstream
/// without reloading WKWebView when switching routes.
final class LocalGateway: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    static let preferredPort: UInt16 = 18765
    static let localGateCookieName = "__agy_local_gate"

    let bundleStore: OfflineBundleStore
    let gateToken: String

    var onAuthExpired: (@Sendable () -> Void)?
    var onUpstreamFailed: (@Sendable (String) -> Void)?
    var onSessionUpdated: (@Sendable (String) -> Void)?
    var onFirstLiveHTMLServed: (@Sendable () -> Void)?

    private let listenerQueue = DispatchQueue(label: "com.antigravity.localgateway.listener")
    private let connectionQueue = DispatchQueue(label: "com.antigravity.localgateway.conn", attributes: .concurrent)
    private let sessionDelegateQueue: OperationQueue = {
        let q = OperationQueue()
        q.name = "com.antigravity.localgateway.urlsession"
        q.maxConcurrentOperationCount = 1
        return q
    }()

    private let lock = NSLock()
    private var listener: NWListener?
    private var isListenerReady = false
    private var boundPort: UInt16 = 0
    private var activeUpstreamOrigin: String?
    private var routeGeneration: UInt64 = 0
    private var upstreamWaiters: [UUID: OnceContinuation<String?, Never>] = [:]
    private var routeChangeWaiters: [UUID: (sinceGeneration: UInt64, cont: OnceContinuation<String?, Never>)] = [:]
    private var activeTasks: [Int: (task: URLSessionDataTask, ctx: ProxyTaskContext)] = [:]
    private var activeWebSockets: [UUID: WebSocketTunnelPair] = [:]
    private var lastUpstreamFailureAt: Date = .distantPast
    private var lastInboundWSActivityAt: Date = .distantPast
    private var lastFirstHTMLNotifyAt: Date = .distantPast

    private lazy var streamingSession: URLSession = {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.timeoutIntervalForRequest = 300
        cfg.timeoutIntervalForResource = 0
        cfg.httpShouldSetCookies = false
        cfg.httpCookieAcceptPolicy = .never
        cfg.requestCachePolicy = .reloadIgnoringLocalCacheData
        cfg.httpMaximumConnectionsPerHost = 12
        return URLSession(configuration: cfg, delegate: self, delegateQueue: sessionDelegateQueue)
    }()

    init(bundleStore: OfflineBundleStore) {
        self.bundleStore = bundleStore
        var bytes = [UInt8](repeating: 0, count: 32)
        _ = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        self.gateToken = bytes.map { String(format: "%02x", $0) }.joined()
        super.init()
    }

    var port: UInt16 {
        lock.withLock { boundPort }
    }

    var baseOrigin: String {
        "http://127.0.0.1:\(port)"
    }

    var activeUpstream: String? {
        lock.withLock { activeUpstreamOrigin }
    }

    var hasActiveWebSocket: Bool {
        lock.withLock { !activeWebSockets.isEmpty }
    }

    func url(forPath path: String) -> URL? {
        let p = path.hasPrefix("/") ? path : "/\(path)"
        return URL(string: baseOrigin + p)
    }

    // MARK: - Listener Lifecycle

    @discardableResult
    func ensureStarted() async throws -> UInt16 {
        let readyPort: UInt16? = lock.withLock {
            if isListenerReady, listener != nil, boundPort > 0 {
                return boundPort
            }
            return nil
        }
        if let readyPort {
            return readyPort
        }

        do {
            return try await startListener(onPort: Self.preferredPort)
        } catch {
            return try await startListener(onPort: 0)
        }
    }

    private func startListener(onPort desiredPort: UInt16) async throws -> UInt16 {
        let params = NWParameters.tcp
        params.allowLocalEndpointReuse = true
        let nwPort: NWEndpoint.Port = desiredPort == 0 ? .any : (NWEndpoint.Port(rawValue: desiredPort) ?? .any)
        params.requiredLocalEndpoint = NWEndpoint.hostPort(host: "127.0.0.1", port: nwPort)

        let newListener = try NWListener(using: params)

        return try await withCheckedThrowingContinuation { cont in
            let once = OnceContinuation<UInt16, Error>(cont)
            newListener.newConnectionHandler = { [weak self] conn in
                self?.acceptConnection(conn)
            }
            newListener.stateUpdateHandler = { [weak self, weak newListener] state in
                guard let self else { return }
                switch state {
                case .ready:
                    let actualPort = newListener?.port?.rawValue ?? desiredPort
                    guard actualPort > 0 else {
                        once.resume(throwing: LocalGatewayError.invalidPort)
                        return
                    }
                    self.lock.withLock {
                        self.listener?.cancel()
                        self.listener = newListener
                        self.isListenerReady = true
                        self.boundPort = actualPort
                    }
                    once.resume(returning: actualPort)
                case .failed(let err):
                    self.lock.withLock {
                        if self.listener === newListener {
                            self.listener = nil
                            self.isListenerReady = false
                        }
                    }
                    newListener?.cancel()
                    once.resume(throwing: err)
                case .cancelled:
                    self.lock.withLock {
                        if self.listener === newListener {
                            self.listener = nil
                            self.isListenerReady = false
                        }
                    }
                    once.resume(throwing: LocalGatewayError.invalidPort)
                case .waiting:
                    self.lock.withLock {
                        if self.listener === newListener {
                            self.isListenerReady = false
                        }
                    }
                default:
                    break
                }
            }
            newListener.start(queue: self.listenerQueue)
        }
    }

    /// Real loopback TCP connect probe to detect silently reclaimed NWListeners
    /// after long iOS background suspension.
    func probeListenerAlive(timeout: TimeInterval = 0.35) async -> Bool {
        let targetPort: UInt16? = lock.withLock {
            guard isListenerReady, listener != nil, boundPort > 0 else { return nil }
            return boundPort
        }
        guard let targetPort, let nwPort = NWEndpoint.Port(rawValue: targetPort) else {
            return false
        }
        let conn = NWConnection(host: "127.0.0.1", port: nwPort, using: .tcp)
        return await withCheckedContinuation { cont in
            let once = OnceContinuation<Bool, Never>(cont)
            conn.stateUpdateHandler = { [weak conn] state in
                switch state {
                case .ready:
                    conn?.cancel()
                    once.resume(returning: true)
                case .failed, .cancelled:
                    conn?.cancel()
                    once.resume(returning: false)
                default:
                    break
                }
            }
            conn.start(queue: connectionQueue)
            connectionQueue.asyncAfter(deadline: .now() + timeout) { [weak conn] in
                conn?.cancel()
                once.resume(returning: false)
            }
        }
    }

    /// Cancels the existing listener and pre-sleep sockets, waits briefly for the
    /// kernel to release port 18765, then rebinds while preserving upstream & gateToken.
    @discardableResult
    func restartListener() async throws -> UInt16 {
        let snapshot: (listener: NWListener?, wsPairs: [WebSocketTunnelPair], tasks: [(task: URLSessionDataTask, ctx: ProxyTaskContext)]) = lock.withLock {
            let l = listener
            listener = nil
            isListenerReady = false
            let wsPairs = Array(activeWebSockets.values)
            activeWebSockets.removeAll()
            let tasks = Array(activeTasks.values)
            return (l, wsPairs, tasks)
        }

        snapshot.listener?.cancel()
        for pair in snapshot.wsPairs {
            pair.cancel()
        }
        for entry in snapshot.tasks {
            entry.ctx.markCancelledByRouteSwitch()
            entry.ctx.completion.resume(returning: false)
            entry.ctx.clientConnection.cancel()
            entry.task.cancel()
        }
        await streamingSession.reset()

        try? await Task.sleep(nanoseconds: 80_000_000)

        do {
            return try await startListener(onPort: Self.preferredPort)
        } catch {
            return try await startListener(onPort: 0)
        }
    }

    func stop() {
        let snapshot: (listener: NWListener?, waiters: [OnceContinuation<String?, Never>], routeWaiters: [OnceContinuation<String?, Never>], wsPairs: [WebSocketTunnelPair], tasks: [(task: URLSessionDataTask, ctx: ProxyTaskContext)]) = lock.withLock {
            let l = listener
            listener = nil
            isListenerReady = false
            let waiters = Array(upstreamWaiters.values)
            upstreamWaiters.removeAll()
            let routeWaiters = routeChangeWaiters.values.map(\.cont)
            routeChangeWaiters.removeAll()
            let wsPairs = Array(activeWebSockets.values)
            activeWebSockets.removeAll()
            let tasks = Array(activeTasks.values)
            return (l, waiters, routeWaiters, wsPairs, tasks)
        }

        snapshot.listener?.cancel()
        for w in snapshot.waiters { w.resume(returning: nil) }
        for w in snapshot.routeWaiters { w.resume(returning: nil) }
        for pair in snapshot.wsPairs {
            pair.cancel()
        }
        for entry in snapshot.tasks {
            entry.ctx.markCancelledByRouteSwitch()
            entry.ctx.completion.resume(returning: false)
            entry.ctx.clientConnection.cancel()
            entry.task.cancel()
        }
    }

    // MARK: - Upstream Route Management

    func failAllWaiters() {
        let snapshot: (waiters: [OnceContinuation<String?, Never>], routeWaiters: [OnceContinuation<String?, Never>]) = lock.withLock {
            let w = Array(upstreamWaiters.values)
            upstreamWaiters.removeAll()
            let rw = routeChangeWaiters.values.map(\.cont)
            routeChangeWaiters.removeAll()
            return (w, rw)
        }
        for w in snapshot.waiters { w.resume(returning: nil) }
        for w in snapshot.routeWaiters { w.resume(returning: nil) }
    }

    func setUpstream(_ origin: String?) {
        let normalized = origin.map { $0.trimmingCharacters(in: CharacterSet(charactersIn: "/")) }
        let snapshot: (waiters: [OnceContinuation<String?, Never>], routeWaiters: [OnceContinuation<String?, Never>]) = lock.withLock {
            activeUpstreamOrigin = normalized
            guard let normalized, !normalized.isEmpty else {
                return ([], [])
            }
            routeGeneration &+= 1
            let gen = routeGeneration
            let w = Array(upstreamWaiters.values)
            upstreamWaiters.removeAll()
            var rw: [OnceContinuation<String?, Never>] = []
            for (id, entry) in routeChangeWaiters where entry.sinceGeneration < gen {
                rw.append(entry.cont)
                routeChangeWaiters.removeValue(forKey: id)
            }
            return (w, rw)
        }

        if let normalized, !normalized.isEmpty {
            for w in snapshot.waiters { w.resume(returning: normalized) }
            for w in snapshot.routeWaiters { w.resume(returning: normalized) }
        }
    }

    /// Hot-swaps the upstream origin and tears down open WebSocket tunnels (and
    /// in-flight HTTP tasks pointing at the old origin) so WKWebView reconnects
    /// transparently over the new route without reloading the page.
    func switchUpstream(to origin: String) {
        let normalized = origin.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let snapshot: (waiters: [OnceContinuation<String?, Never>], routeWaiters: [OnceContinuation<String?, Never>], wsToClose: [WebSocketTunnelPair], tasksToCancel: [(task: URLSessionDataTask, ctx: ProxyTaskContext)], hasRemainingTasks: Bool, changed: Bool) = lock.withLock {
            let changed = (activeUpstreamOrigin?.caseInsensitiveCompare(normalized) != .orderedSame)
            activeUpstreamOrigin = normalized
            routeGeneration &+= 1
            let gen = routeGeneration
            let waiters = Array(upstreamWaiters.values)
            upstreamWaiters.removeAll()
            var routeWaiters: [OnceContinuation<String?, Never>] = []
            for (id, entry) in routeChangeWaiters where entry.sinceGeneration < gen {
                routeWaiters.append(entry.cont)
                routeChangeWaiters.removeValue(forKey: id)
            }

            var wsToClose: [WebSocketTunnelPair] = []
            var tasksToCancel: [(task: URLSessionDataTask, ctx: ProxyTaskContext)] = []
            var remaining = activeTasks.count
            if changed {
                wsToClose = Array(activeWebSockets.values)
                activeWebSockets.removeAll()
                for (_, entry) in activeTasks where entry.ctx.upstreamOrigin.caseInsensitiveCompare(normalized) != .orderedSame {
                    tasksToCancel.append(entry)
                }
                remaining = activeTasks.count - tasksToCancel.count
            }
            return (waiters, routeWaiters, wsToClose, tasksToCancel, remaining > 0, changed)
        }

        for w in snapshot.waiters { w.resume(returning: normalized) }
        for w in snapshot.routeWaiters { w.resume(returning: normalized) }
        for pair in snapshot.wsToClose {
            pair.cancel()
        }
        for entry in snapshot.tasksToCancel {
            // Immediately unblock proxyHTTPRequest & close the loopback socket;
            // OnceContinuation ensures didCompleteWithError remains idempotent.
            entry.ctx.markCancelledByRouteSwitch()
            entry.ctx.completion.resume(returning: false)
            entry.ctx.clientConnection.cancel()
            entry.task.cancel()
        }
        if snapshot.changed {
            streamingSession.reset {}
        }
    }

    /// Suspends upstream routing before route probing begins on an interface change
    /// or stale background wake: clears `activeUpstreamOrigin`, immediately closes
    /// dead WebSocket tunnels and stale non-static HTTP tasks, and flushes pooled
    /// keep-alive sockets so incoming WKWebView reconnects park cleanly in
    /// `waitForUpstream` instead of failing into dead sockets and spiking backoff.
    func prepareForRouteChange(includeStaticAssets: Bool = false) {
        let snapshot: (wsToClose: [WebSocketTunnelPair], tasksToCancel: [(task: URLSessionDataTask, ctx: ProxyTaskContext)]) = lock.withLock {
            activeUpstreamOrigin = nil
            routeGeneration &+= 1
            let ws = Array(activeWebSockets.values)
            activeWebSockets.removeAll()
            var tasks: [(task: URLSessionDataTask, ctx: ProxyTaskContext)] = []
            for (_, entry) in activeTasks {
                if !includeStaticAssets && entry.ctx.isCacheableCandidate {
                    continue
                }
                tasks.append(entry)
            }
            return (ws, tasks)
        }
        for pair in snapshot.wsToClose {
            pair.cancel()
        }
        for entry in snapshot.tasksToCancel {
            entry.ctx.markCancelledByRouteSwitch()
            entry.ctx.completion.resume(returning: false)
            entry.ctx.clientConnection.cancel()
            entry.task.cancel()
        }
        streamingSession.reset {}
    }

    /// Bumps the route generation without tearing down healthy sockets so an
    /// in-flight WebSocket failover waiter retries promptly on the confirmed origin
    /// (for example after Wi-Fi -> 5G transition on the same public domain).
    func notifyUpstreamRecovered() {
        let snapshot: (origin: String?, waiters: [OnceContinuation<String?, Never>]) = lock.withLock {
            guard let cur = activeUpstreamOrigin, !cur.isEmpty else { return (nil, []) }
            routeGeneration &+= 1
            let gen = routeGeneration
            var rw: [OnceContinuation<String?, Never>] = []
            for (id, entry) in routeChangeWaiters where entry.sinceGeneration < gen {
                rw.append(entry.cont)
                routeChangeWaiters.removeValue(forKey: id)
            }
            return (cur, rw)
        }
        if let origin = snapshot.origin {
            for w in snapshot.waiters { w.resume(returning: origin) }
        }
    }

    /// Returns true if the gateway likely holds stale/dead upstream sockets
    /// after returning from background or a weak-network outage.
    func needsReconnectAfterBackground(awayDuration: TimeInterval) -> Bool {
        lock.withLock {
            if activeWebSockets.isEmpty {
                return true
            }
            if awayDuration >= 15.0 {
                return true
            }
            if Date().timeIntervalSince(lastInboundWSActivityAt) >= 15.0 {
                return true
            }
            if Date().timeIntervalSince(lastUpstreamFailureAt) <= awayDuration + 5.0 {
                return true
            }
            return false
        }
    }

    /// Drops zombie WebSocket tunnels and cancels stale/non-static HTTP tasks
    /// without changing the active upstream origin, killing fresh CSS/JS fetches,
    /// or reloading WKWebView.
    func resetConnectionsForReconnect(minTaskAge: TimeInterval = 0, includeStaticAssets: Bool = false, forceCloseWebSockets: Bool = true) {
        let now = Date()
        let snapshot: (origin: String?, routeWaiters: [OnceContinuation<String?, Never>], wsToClose: [WebSocketTunnelPair], tasksToCancel: [(task: URLSessionDataTask, ctx: ProxyTaskContext)], hasRemainingTasks: Bool) = lock.withLock {
            let shouldCloseWS = forceCloseWebSockets || now.timeIntervalSince(lastInboundWSActivityAt) >= 5.0
            let ws = shouldCloseWS ? Array(activeWebSockets.values) : []
            if shouldCloseWS {
                activeWebSockets.removeAll()
            }
            var tasks: [(task: URLSessionDataTask, ctx: ProxyTaskContext)] = []
            for (_, entry) in activeTasks {
                if !includeStaticAssets && entry.ctx.isCacheableCandidate {
                    continue
                }
                if now.timeIntervalSince(entry.ctx.startedAt) >= minTaskAge {
                    tasks.append(entry)
                }
            }
            let remaining = activeTasks.count > tasks.count
            var rw: [OnceContinuation<String?, Never>] = []
            if let cur = activeUpstreamOrigin, !cur.isEmpty {
                routeGeneration &+= 1
                let gen = routeGeneration
                for (id, entry) in routeChangeWaiters where entry.sinceGeneration < gen {
                    rw.append(entry.cont)
                    routeChangeWaiters.removeValue(forKey: id)
                }
            }
            return (activeUpstreamOrigin, rw, ws, tasks, remaining)
        }
        for pair in snapshot.wsToClose {
            pair.cancel()
        }
        for entry in snapshot.tasksToCancel {
            entry.ctx.markCancelledByRouteSwitch()
            entry.ctx.completion.resume(returning: false)
            entry.ctx.clientConnection.cancel()
            entry.task.cancel()
        }
        streamingSession.reset {}
        if let origin = snapshot.origin {
            for w in snapshot.routeWaiters { w.resume(returning: origin) }
        }
    }

    func waitForUpstream(timeout: TimeInterval = 5.0) async -> String? {
        if let cur = lock.withLock({ activeUpstreamOrigin }), !cur.isEmpty {
            return cur
        }

        return await withCheckedContinuation { cont in
            let once = OnceContinuation<String?, Never>(cont)
            let waiterId = UUID()
            let immediate: String? = lock.withLock {
                if let cur = activeUpstreamOrigin, !cur.isEmpty {
                    return cur
                }
                upstreamWaiters[waiterId] = once
                return nil
            }
            if let immediate {
                once.resume(returning: immediate)
                return
            }

            connectionQueue.asyncAfter(deadline: .now() + timeout) { [weak self] in
                _ = self?.lock.withLock {
                    self?.upstreamWaiters.removeValue(forKey: waiterId)
                }
                once.resume(returning: nil)
            }
        }
    }

    func waitForRouteChangeOrRecovery(sinceGeneration: UInt64, timeout: TimeInterval = 1.8) async -> String? {
        if let cur = lock.withLock({
            (routeGeneration > sinceGeneration && activeUpstreamOrigin?.isEmpty == false) ? activeUpstreamOrigin : nil
        }) {
            return cur
        }
        return await withCheckedContinuation { cont in
            let once = OnceContinuation<String?, Never>(cont)
            let waiterId = UUID()
            let immediate: String? = lock.withLock {
                if routeGeneration > sinceGeneration, let cur = activeUpstreamOrigin, !cur.isEmpty {
                    return cur
                }
                routeChangeWaiters[waiterId] = (sinceGeneration, once)
                return nil
            }
            if let immediate {
                once.resume(returning: immediate)
                return
            }
            connectionQueue.asyncAfter(deadline: .now() + timeout) { [weak self] in
                _ = self?.lock.withLock {
                    self?.routeChangeWaiters.removeValue(forKey: waiterId)
                }
                once.resume(returning: nil)
            }
        }
    }

    // MARK: - Client Connection Handling

    private func acceptConnection(_ conn: NWConnection) {
        conn.start(queue: connectionQueue)
        Task.detached { [weak self] in
            guard let self else {
                conn.cancel()
                return
            }
            await self.handleClientConnection(conn)
        }
    }

    private func handleClientConnection(_ conn: NWConnection) async {
        var leftover = Data()
        while true {
            let reader = BufferedNWReader(connection: conn, initialBuffer: leftover)
            guard let (headerData, afterHeaders) = (try? await reader.readHeaders()) ?? nil else {
                conn.cancel()
                return
            }
            guard let req = Self.parseHTTPRequest(headerData: headerData, leftover: afterHeaders) else {
                await Self.sendSimpleResponse(on: conn, status: 400, reason: "Bad Request", body: "Bad Request", close: true)
                conn.cancel()
                return
            }

            if !isAuthorizedLocalRequest(req) {
                await Self.sendSimpleResponse(on: conn, status: 403, reason: "Forbidden", body: "Forbidden", close: true)
                conn.cancel()
                return
            }

            if req.isWebSocketUpgrade {
                await handleWebSocketUpgrade(req, clientConn: conn)
                return
            }

            // Read request body if present.
            let bodyData: Data
            do {
                if req.isChunkedBody {
                    bodyData = try await reader.readChunkedBody()
                } else if req.contentLength > 0 {
                    bodyData = try await reader.readExact(count: req.contentLength)
                } else {
                    bodyData = Data()
                }
            } catch {
                await Self.sendSimpleResponse(on: conn, status: 400, reason: "Bad Request", body: "Invalid body", close: true)
                conn.cancel()
                return
            }
            leftover = reader.drainRemainingBuffer()

            let closeAfter = req.wantsConnectionClose

            // Offline fast-path for GET / HEAD.
            if req.method == "GET" || req.method == "HEAD" {
                if Self.isOfflineHTMLCandidate(req),
                   bundleStore.hasActiveBundle,
                   SessionCookieStore.shared.load() != nil,
                   let html = bundleStore.cachedHTML() {
                    let ok = await Self.sendBufferedResponse(
                        on: conn,
                        status: 200,
                        reason: "OK",
                        contentType: "text/html; charset=utf-8",
                        cacheControl: "no-store",
                        body: req.method == "HEAD" ? nil : html,
                        contentLength: html.count,
                        close: closeAfter
                    )
                    if !ok || closeAfter {
                        conn.cancel()
                        return
                    }
                    continue
                }

                if bundleStore.shouldCacheStaticAsset(path: req.pathOnly),
                   let cached = bundleStore.cachedAsset(forPathAndQuery: req.target) {
                    let ok = await Self.sendBufferedResponse(
                        on: conn,
                        status: cached.statusCode,
                        reason: "OK",
                        contentType: cached.contentType,
                        cacheControl: "private, max-age=300",
                        body: req.method == "HEAD" ? nil : cached.body,
                        contentLength: cached.body.count,
                        close: closeAfter
                    )
                    if !ok || closeAfter {
                        conn.cancel()
                        return
                    }
                    continue
                }
            }

            let keepAlive = await proxyHTTPRequest(req, body: bodyData, clientConn: conn, closeAfter: closeAfter)
            if !keepAlive || closeAfter {
                conn.cancel()
                return
            }
        }
    }

    private func isAuthorizedLocalRequest(_ req: ParsedHTTPRequest) -> Bool {
        if req.isSidecarCapabilityRequest {
            return true
        }
        let cookies = Self.parseCookieHeader(req.headerValues("Cookie"))
        return cookies[Self.localGateCookieName] == gateToken
    }

    // MARK: - Streaming HTTP Proxy

    private func proxyHTTPRequest(_ req: ParsedHTTPRequest, body: Data, clientConn: NWConnection, closeAfter: Bool) async -> Bool {
        let isCacheableCandidate = (req.method == "GET") && bundleStore.shouldCacheStaticAsset(path: req.pathOnly)
        let waitTimeout: TimeInterval = isCacheableCandidate ? 6.0 : 3.5
        guard let upstreamOrigin = await waitForUpstream(timeout: waitTimeout) else {
            await Self.sendSimpleResponse(
                on: clientConn,
                status: 503,
                reason: "Service Unavailable",
                body: "Upstream not available",
                close: true
            )
            return false
        }
        guard let upstreamURL = URL(string: upstreamOrigin + req.target) else {
            await Self.sendSimpleResponse(
                on: clientConn,
                status: 502,
                reason: "Bad Gateway",
                body: "Invalid upstream URL",
                close: true
            )
            return false
        }

        var urlReq = URLRequest(url: upstreamURL)
        urlReq.httpMethod = req.method
        urlReq.timeoutInterval = Self.isLikelyStreamingRequest(req) ? 300 : 15
        if !body.isEmpty {
            urlReq.httpBody = body
        }

        let strippedHeaders: Set<String> = [
            "host", "connection", "keep-alive", "proxy-connection",
            "te", "trailer", "transfer-encoding", "upgrade",
            "content-length", "accept-encoding", "cookie",
            "origin", "referer",
        ]
        for (name, value) in req.headers {
            let lower = name.lowercased()
            if strippedHeaders.contains(lower) || lower.hasPrefix("sec-fetch-") {
                continue
            }
            if isCacheableCandidate && (lower == "if-none-match" || lower == "if-modified-since") {
                continue
            }
            urlReq.addValue(value, forHTTPHeaderField: name)
        }

        let rawOrigin = req.header("Origin")?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let isNullOrigin = rawOrigin.lowercased() == "null"
        if isNullOrigin {
            // Preserve opaque sandboxed iframe Origin ("null") so agy-server echoes
            // Access-Control-Allow-Origin: null for sidecar CORS preflight & fetch requests.
            urlReq.setValue("null", forHTTPHeaderField: "Origin")
        } else if !rawOrigin.isEmpty {
            urlReq.setValue(upstreamOrigin, forHTTPHeaderField: "Origin")
        }
        if let referer = req.header("Referer"), !referer.isEmpty {
            let localPrefix = baseOrigin
            if referer.lowercased().hasPrefix(localPrefix.lowercased()) {
                let suffix = String(referer.dropFirst(localPrefix.count))
                urlReq.setValue(upstreamOrigin + suffix, forHTTPHeaderField: "Referer")
            } else {
                urlReq.setValue(upstreamOrigin + "/", forHTTPHeaderField: "Referer")
            }
        }

        if let cookieHeader = buildUpstreamCookieHeader(from: req.headerValues("Cookie"), isSidecar: req.isSidecarCapabilityRequest) {
            urlReq.setValue(cookieHeader, forHTTPHeaderField: "Cookie")
        }

        let trackFirstLiveHTML = (req.method == "GET")
            && (req.pathOnly == "/")
            && (req.header("Accept")?.contains("text/html") ?? false)
            && !bundleStore.hasActiveBundle

        return await withCheckedContinuation { cont in
            let once = OnceContinuation<Bool, Never>(cont)
            let ctx = ProxyTaskContext(
                clientConnection: clientConn,
                method: req.method,
                pathAndQuery: req.target,
                pathOnly: req.pathOnly,
                upstreamOrigin: upstreamOrigin,
                upstreamURL: upstreamURL,
                isSidecar: req.isSidecarCapabilityRequest,
                closeAfter: closeAfter,
                isCacheableCandidate: isCacheableCandidate,
                trackFirstLiveHTML: trackFirstLiveHTML,
                completion: once
            )
            let task = streamingSession.dataTask(with: urlReq)
            lock.withLock {
                activeTasks[task.taskIdentifier] = (task, ctx)
            }
            task.resume()
        }
    }

    private static func isLikelyStreamingRequest(_ req: ParsedHTTPRequest) -> Bool {
        if let accept = req.header("Accept")?.lowercased(), accept.contains("text/event-stream") {
            return true
        }
        if let ct = req.header("Content-Type")?.lowercased(), ct.contains("application/connect+") {
            return true
        }
        let lowerPath = req.pathOnly.lowercased()
        return lowerPath.contains("stream")
            || lowerPath.contains("subscribe")
            || lowerPath.contains("watch")
            || lowerPath.contains("events")
    }

    private func buildUpstreamCookieHeader(from values: [String], isSidecar: Bool) -> String? {
        var pairs = Self.parseCookiePairs(values).filter { $0.name != Self.localGateCookieName }
        if !isSidecar {
            pairs.removeAll { $0.name == "agy_session" }
            if let session = SessionCookieStore.shared.load(), !session.isEmpty {
                pairs.append(("agy_session", session))
            }
        }
        guard !pairs.isEmpty else { return nil }
        return pairs.map { "\($0.name)=\($0.value)" }.joined(separator: "; ")
    }

    // MARK: - URLSessionDataDelegate

    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }

    func urlSession(
        _ session: URLSession,
        dataTask: URLSessionDataTask,
        didReceive response: URLResponse,
        completionHandler: @escaping (URLSession.ResponseDisposition) -> Void
    ) {
        guard let ctx = lookupTaskContext(dataTask.taskIdentifier), !ctx.cancelledByRouteSwitch else {
            completionHandler(.cancel)
            return
        }
        guard let http = response as? HTTPURLResponse else {
            completionHandler(.cancel)
            return
        }

        ctx.statusCode = http.statusCode
        ctx.contentType = http.value(forHTTPHeaderField: "Content-Type") ?? ""
        ctx.bodyAllowed = (ctx.method != "HEAD")
            && http.statusCode != 204
            && http.statusCode != 304
            && !(100..<200).contains(http.statusCode)

        // Sync agy_session Set-Cookie into Keychain and detect logout/expiry.
        let headerFields = Self.stringHeaderDictionary(from: http.allHeaderFields)
        let cookies = HTTPCookie.cookies(withResponseHeaderFields: headerFields, for: ctx.upstreamURL)
        for c in cookies where c.name == "agy_session" {
            let expired = c.value.isEmpty || (c.expiresDate.map { $0 <= Date() } ?? false)
            if expired {
                SessionCookieStore.shared.delete()
            } else {
                SessionCookieStore.shared.save(c.value)
                onSessionUpdated?(c.value)
            }
        }

        if let rawSetCookie = http.value(forHTTPHeaderField: "Set-Cookie"),
           rawSetCookie.contains("agy_session="),
           (rawSetCookie.lowercased().contains("max-age=0") || rawSetCookie.lowercased().contains("max-age=-")) {
            SessionCookieStore.shared.delete()
        }

        let isAuthExempt = ctx.pathOnly.hasPrefix("/__agy/login")
            || ctx.pathOnly.hasPrefix("/__agy/handoff")
            || ctx.pathOnly.hasPrefix("/__agy/api/login")
            || ctx.pathOnly.hasPrefix("/__agy/api/powertools/ping")
            || ctx.isSidecar

        if !isAuthExempt {
            if http.statusCode == 401 {
                SessionCookieStore.shared.delete()
                onAuthExpired?()
            } else if http.statusCode == 302 || http.statusCode == 303 || http.statusCode == 307 {
                if let loc = http.value(forHTTPHeaderField: "Location"),
                   loc.hasPrefix("/__agy/login") || loc.contains("/__agy/login") {
                    SessionCookieStore.shared.delete()
                    onAuthExpired?()
                }
            }
        }

        if ctx.isCacheableCandidate && http.statusCode == 200 && !ctx.contentType.lowercased().contains("text/html") {
            ctx.writeThroughBuffer = Data()
        }
        if ctx.trackFirstLiveHTML && http.statusCode == 200 && ctx.contentType.lowercased().contains("text/html") {
            ctx.liveHTMLProbeBuffer = Data()
        }

        var raw = "HTTP/1.1 \(http.statusCode) \(Self.reasonPhrase(for: http.statusCode))\r\n"
        let skipResponseHeaders: Set<String> = [
            "transfer-encoding", "content-length", "content-encoding",
            "connection", "keep-alive", "set-cookie",
        ]
        for (rawKey, rawVal) in http.allHeaderFields {
            let key = String(describing: rawKey)
            let val = String(describing: rawVal)
            let lower = key.lowercased()
            if skipResponseHeaders.contains(lower) {
                continue
            }
            if lower == "location" {
                raw += "Location: \(Self.rewriteLocation(val, upstreamOrigin: ctx.upstreamOrigin))\r\n"
                continue
            }
            if lower == "access-control-allow-origin" {
                let rewritten = Self.rewriteCORSOrigin(val, upstreamOrigin: ctx.upstreamOrigin, localOrigin: baseOrigin)
                raw += "Access-Control-Allow-Origin: \(rewritten)\r\n"
                continue
            }
            if lower == "content-security-policy" {
                let rewritten = Self.rewriteCSPOrigins(val, upstreamOrigin: ctx.upstreamOrigin, localOrigin: baseOrigin)
                raw += "Content-Security-Policy: \(rewritten)\r\n"
                continue
            }
            raw += "\(key): \(val)\r\n"
        }

        // Forward non-agy_session cookies stripped of Secure/Domain for local HTTP loopback.
        for c in cookies where c.name != "agy_session" && c.name != Self.localGateCookieName {
            let path = c.path.isEmpty ? "/" : c.path
            raw += "Set-Cookie: \(c.name)=\(c.value); Path=\(path)\r\n"
        }

        if ctx.bodyAllowed {
            raw += "Transfer-Encoding: chunked\r\n"
        } else if ctx.method == "HEAD", let cl = http.value(forHTTPHeaderField: "Content-Length") {
            raw += "Content-Length: \(cl)\r\n"
        }
        raw += "Connection: \(ctx.closeAfter ? "close" : "keep-alive")\r\n\r\n"

        ctx.headersSent = true
        Self.enqueueSend(Data(raw.utf8), on: ctx.clientConnection)
        completionHandler(.allow)
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        guard let ctx = lookupTaskContext(dataTask.taskIdentifier), !data.isEmpty else { return }
        if ctx.bodyAllowed {
            var chunk = Data("\(String(data.count, radix: 16))\r\n".utf8)
            chunk.append(data)
            chunk.append(Data("\r\n".utf8))
            Self.enqueueSend(chunk, on: ctx.clientConnection)
        }
        if var buf = ctx.writeThroughBuffer {
            if buf.count + data.count <= OfflineBundleStore.maxWriteThroughBytes {
                buf.append(data)
                ctx.writeThroughBuffer = buf
            } else {
                ctx.writeThroughBuffer = nil
            }
        }
        if var htmlBuf = ctx.liveHTMLProbeBuffer, htmlBuf.count < 512 * 1024 {
            htmlBuf.append(data.prefix(512 * 1024 - htmlBuf.count))
            ctx.liveHTMLProbeBuffer = htmlBuf
        }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        let entry = lock.withLock {
            activeTasks.removeValue(forKey: task.taskIdentifier)
        }
        guard let ctx = entry?.ctx else { return }

        if let error {
            let nsErr = error as NSError
            let isCancelled = ctx.cancelledByRouteSwitch || (nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled)
            if !isCancelled {
                emitUpstreamFailure(ctx.upstreamOrigin)
            }
            if !ctx.headersSent {
                let msg = "Upstream request failed"
                let resp = "HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: \(msg.utf8.count)\r\nConnection: close\r\n\r\n\(msg)"
                ctx.clientConnection.send(content: Data(resp.utf8), completion: .contentProcessed { _ in
                    ctx.completion.resume(returning: false)
                })
                return
            }
            ctx.completion.resume(returning: false)
            return
        }

        if let buf = ctx.writeThroughBuffer, !buf.isEmpty {
            bundleStore.storeWriteThroughAsset(pathAndQuery: ctx.pathAndQuery, body: buf, contentType: ctx.contentType)
        }
        if let htmlBuf = ctx.liveHTMLProbeBuffer,
           let htmlStr = String(data: htmlBuf, encoding: .utf8),
           htmlStr.contains("__APP_CONFIG__") {
            emitFirstLiveHTMLServed()
        }

        if ctx.bodyAllowed {
            ctx.clientConnection.send(content: Data("0\r\n\r\n".utf8), completion: .contentProcessed { sendErr in
                ctx.completion.resume(returning: sendErr == nil)
            })
        } else {
            ctx.completion.resume(returning: true)
        }
    }

    private func lookupTaskContext(_ taskId: Int) -> ProxyTaskContext? {
        lock.withLock { activeTasks[taskId]?.ctx }
    }

    // MARK: - Raw Byte-Stream WebSocket Tunnel

    private func handleWebSocketUpgrade(_ req: ParsedHTTPRequest, clientConn: NWConnection) async {
        // Keep initial wait + dial + handshake inside main.js's 4s dialTimeoutMs, and
        // allow one transparent in-call failover retry if AppViewModel switches or recovers routes.
        var lastAttemptGeneration: UInt64 = 0
        var attempt = 0

        while attempt < 2 {
            let upstreamOrigin: String?
            if attempt == 0 {
                upstreamOrigin = await waitForUpstream(timeout: 3.2)
            } else {
                upstreamOrigin = await waitForRouteChangeOrRecovery(sinceGeneration: lastAttemptGeneration, timeout: 1.8)
            }
            attempt += 1

            guard let upstreamOrigin, !upstreamOrigin.isEmpty else {
                await Self.sendSimpleResponse(on: clientConn, status: 503, reason: "Service Unavailable", body: "Upstream unavailable", close: true)
                clientConn.cancel()
                return
            }
            lastAttemptGeneration = lock.withLock { routeGeneration }
            guard let comps = URLComponents(string: upstreamOrigin),
                  let scheme = comps.scheme?.lowercased(),
                  let host = comps.host, !host.isEmpty else {
                await Self.sendSimpleResponse(on: clientConn, status: 502, reason: "Bad Gateway", body: "Invalid upstream", close: true)
                clientConn.cancel()
                return
            }

            let isTLS = (scheme == "https")
            let portNum = comps.port ?? (isTLS ? 443 : 80)
            guard let nwPort = NWEndpoint.Port(rawValue: UInt16(portNum)) else {
                await Self.sendSimpleResponse(on: clientConn, status: 502, reason: "Bad Gateway", body: "Invalid port", close: true)
                clientConn.cancel()
                return
            }

            let isLAN = Self.isLANHost(host)
            let dialTimeout: TimeInterval = isLAN ? 0.8 : 2.2
            let hsTimeout: TimeInterval = isLAN ? 1.2 : 2.2

            let tcpOpts = NWProtocolTCP.Options()
            tcpOpts.enableKeepalive = true
            tcpOpts.keepaliveIdle = 15
            tcpOpts.keepaliveInterval = 5
            tcpOpts.keepaliveCount = 3
            let params: NWParameters
            if isTLS {
                let tlsOpts = NWProtocolTLS.Options()
                // Force HTTP/1.1 ALPN so WebSocket Upgrade never negotiates HTTP/2.
                sec_protocol_options_add_tls_application_protocol(tlsOpts.securityProtocolOptions, "http/1.1")
                params = NWParameters(tls: tlsOpts, tcp: tcpOpts)
            } else {
                params = NWParameters(tls: nil, tcp: tcpOpts)
            }

            let upstreamConn = NWConnection(host: NWEndpoint.Host(host), port: nwPort, using: params)
            do {
                try await connectUpstream(upstreamConn, timeout: dialTimeout)
            } catch {
                upstreamConn.cancel()
                emitUpstreamFailure(upstreamOrigin)
                if attempt < 2 {
                    continue
                }
                await Self.sendSimpleResponse(on: clientConn, status: 502, reason: "Bad Gateway", body: "WebSocket upstream unreachable", close: true)
                clientConn.cancel()
                return
            }

            // If route switched while TCP/TLS handshake was in flight, retry once on the new origin.
            if let cur = activeUpstream, cur.caseInsensitiveCompare(upstreamOrigin) != .orderedSame {
                upstreamConn.cancel()
                if attempt < 2 {
                    continue
                }
                clientConn.cancel()
                return
            }

            let defaultPort = isTLS ? 443 : 80
            let hostHeader = (portNum == defaultPort) ? host : "\(host):\(portNum)"
            var hs = "GET \(req.target) HTTP/1.1\r\n"
            let reqOrigin = req.header("Origin")?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let wsOrigin = (req.isSidecarCapabilityRequest && reqOrigin.lowercased() == "null") ? "null" : upstreamOrigin
            hs += "Host: \(hostHeader)\r\n"
            hs += "Origin: \(wsOrigin)\r\n"
            hs += "Upgrade: websocket\r\n"
            hs += "Connection: Upgrade\r\n"

            for name in ["Sec-WebSocket-Key", "Sec-WebSocket-Version", "Sec-WebSocket-Protocol", "Sec-WebSocket-Extensions", "User-Agent"] {
                if let val = req.header(name), !val.isEmpty {
                    hs += "\(name): \(val)\r\n"
                }
            }
            if let cookieHeader = buildUpstreamCookieHeader(from: req.headerValues("Cookie"), isSidecar: req.isSidecarCapabilityRequest) {
                hs += "Cookie: \(cookieHeader)\r\n"
            }
            hs += "\r\n"

            do {
                try await Self.sendAll(Data(hs.utf8), on: upstreamConn)
            } catch {
                upstreamConn.cancel()
                emitUpstreamFailure(upstreamOrigin)
                if attempt < 2 {
                    continue
                }
                clientConn.cancel()
                return
            }

            let handshakeTimeout = DispatchWorkItem {
                upstreamConn.cancel()
            }
            connectionQueue.asyncAfter(deadline: .now() + hsTimeout, execute: handshakeTimeout)
            let reader = BufferedNWReader(connection: upstreamConn)
            let headerResult = (try? await reader.readHeaders()) ?? nil
            handshakeTimeout.cancel()

            guard let (respHeaderData, trailingBytes) = headerResult else {
                upstreamConn.cancel()
                emitUpstreamFailure(upstreamOrigin)
                if attempt < 2 {
                    continue
                }
                await Self.sendSimpleResponse(on: clientConn, status: 502, reason: "Bad Gateway", body: "WebSocket handshake failed", close: true)
                clientConn.cancel()
                return
            }

            if let cur = activeUpstream, cur.caseInsensitiveCompare(upstreamOrigin) != .orderedSame {
                upstreamConn.cancel()
                if attempt < 2 {
                    continue
                }
                clientConn.cancel()
                return
            }

            let headerText = String(decoding: respHeaderData, as: UTF8.self)
            let statusLine = headerText.split(separator: "\r\n", maxSplits: 1).first.map(String.init) ?? ""
            if statusLine.contains(" 401 ") && !req.isSidecarCapabilityRequest {
                SessionCookieStore.shared.delete()
                onAuthExpired?()
            }

            let isServerError = statusLine.contains(" 500 ")
                || statusLine.contains(" 502 ")
                || statusLine.contains(" 503 ")
                || statusLine.contains(" 504 ")
            if isServerError {
                emitUpstreamFailure(upstreamOrigin)
                if attempt < 2 {
                    upstreamConn.cancel()
                    continue
                }
            }

            var rawResp = respHeaderData
            rawResp.append(Data("\r\n\r\n".utf8))
            if !trailingBytes.isEmpty {
                rawResp.append(trailingBytes)
            }
            do {
                try await Self.sendAll(rawResp, on: clientConn)
            } catch {
                upstreamConn.cancel()
                clientConn.cancel()
                return
            }

            guard statusLine.contains(" 101 ") else {
                upstreamConn.cancel()
                clientConn.cancel()
                return
            }

            let tunnelId = UUID()
            let pair = WebSocketTunnelPair(client: clientConn, upstream: upstreamConn)
            lock.withLock {
                activeWebSockets[tunnelId] = pair
                lastInboundWSActivityAt = Date()
            }

            let cleanup: @Sendable () -> Void = { [weak self] in
                let removed = self?.lock.withLock {
                    self?.activeWebSockets.removeValue(forKey: tunnelId)
                }
                if let removed {
                    removed.cancel()
                } else {
                    pair.cancel()
                }
            }

            // Detect half-open drops after Wi-Fi <-> 5G transitions promptly instead of waiting for read timeout.
            upstreamConn.viabilityUpdateHandler = { [weak self, weak pair] isViable in
                guard let pair, !pair.isClosed else { return }
                if isViable {
                    pair.setViabilityWork(nil)
                    return
                }
                let work = DispatchWorkItem { [weak self, weak pair] in
                    guard let pair, !pair.isClosed else { return }
                    cleanup()
                    self?.emitUpstreamFailure(upstreamOrigin)
                }
                pair.setViabilityWork(work)
                self?.connectionQueue.asyncAfter(deadline: .now() + 0.8, execute: work)
            }
            upstreamConn.stateUpdateHandler = { [weak self, weak pair] state in
                guard let pair, !pair.isClosed else { return }
                switch state {
                case .failed:
                    cleanup()
                    self?.emitUpstreamFailure(upstreamOrigin)
                case .cancelled:
                    cleanup()
                default:
                    break
                }
            }

            pumpRaw(from: clientConn, to: upstreamConn, isInbound: false, onDone: cleanup)
            pumpRaw(from: upstreamConn, to: clientConn, isInbound: true, onDone: cleanup)
            return
        }
    }

    private func connectUpstream(_ conn: NWConnection, timeout: TimeInterval) async throws {
        try await withCheckedThrowingContinuation { cont in
            let once = OnceContinuation<Void, Error>(cont)
            conn.stateUpdateHandler = { state in
                switch state {
                case .ready:
                    once.resume(returning: ())
                case .failed(let err):
                    once.resume(throwing: err)
                case .cancelled:
                    once.resume(throwing: LocalGatewayError.upstreamTimeout)
                default:
                    break
                }
            }
            conn.start(queue: connectionQueue)
            connectionQueue.asyncAfter(deadline: .now() + timeout) {
                once.resume(throwing: LocalGatewayError.upstreamTimeout)
            }
        }
    }

    private func pumpRaw(from src: NWConnection, to dst: NWConnection, isInbound: Bool, onDone: @escaping @Sendable () -> Void) {
        src.receive(minimumIncompleteLength: 1, maximumLength: 65_536) { [weak self] content, _, isComplete, error in
            guard let self else {
                onDone()
                return
            }
            if error != nil {
                onDone()
                return
            }
            if let data = content, !data.isEmpty {
                if isInbound {
                    self.lock.withLock {
                        self.lastInboundWSActivityAt = Date()
                    }
                }
                dst.send(content: data, completion: .contentProcessed { sendErr in
                    if sendErr != nil || isComplete {
                        onDone()
                    } else {
                        self.pumpRaw(from: src, to: dst, isInbound: isInbound, onDone: onDone)
                    }
                })
                return
            }
            if isComplete {
                onDone()
            } else {
                self.pumpRaw(from: src, to: dst, isInbound: isInbound, onDone: onDone)
            }
        }
    }

    // MARK: - Rate-Limited Callbacks

    private func emitUpstreamFailure(_ origin: String) {
        let shouldFire: Bool = lock.withLock {
            let now = Date()
            if now.timeIntervalSince(lastUpstreamFailureAt) >= 0.8 {
                lastUpstreamFailureAt = now
                return true
            }
            return false
        }
        if shouldFire {
            onUpstreamFailed?(origin)
        }
    }

    private func emitFirstLiveHTMLServed() {
        let shouldFire: Bool = lock.withLock {
            let now = Date()
            if now.timeIntervalSince(lastFirstHTMLNotifyAt) >= 5.0 {
                lastFirstHTMLNotifyAt = now
                return true
            }
            return false
        }
        if shouldFire {
            onFirstLiveHTMLServed?()
        }
    }

    // MARK: - HTTP Parsing & Response Helpers

    private static func parseHTTPRequest(headerData: Data, leftover: Data) -> ParsedHTTPRequest? {
        guard let text = String(data: headerData, encoding: .isoLatin1) else { return nil }
        let lines = text.components(separatedBy: "\r\n")
        guard let requestLine = lines.first, !requestLine.isEmpty else { return nil }
        let parts = requestLine.split(separator: " ", maxSplits: 2, omittingEmptySubsequences: true)
        guard parts.count >= 2 else { return nil }

        let method = String(parts[0]).uppercased()
        var target = String(parts[1])
        if let url = URL(string: target), url.scheme != nil, let path = URLComponents(string: target) {
            target = (path.percentEncodedPath.isEmpty ? "/" : path.percentEncodedPath)
                + (path.percentEncodedQuery.map { "?\($0)" } ?? "")
        }
        if !target.hasPrefix("/") {
            target = "/" + target
        }
        let pathOnly = target.split(separator: "?", maxSplits: 1).first.map(String.init) ?? target
        let httpVersion = parts.count == 3 ? String(parts[2]).uppercased() : "HTTP/1.1"

        var headers: [(String, String)] = []
        for line in lines.dropFirst() {
            guard let colon = line.firstIndex(of: ":") else { continue }
            let name = String(line[..<colon]).trimmingCharacters(in: .whitespaces)
            let value = String(line[line.index(after: colon)...]).trimmingCharacters(in: .whitespaces)
            headers.append((name, value))
        }

        return ParsedHTTPRequest(
            method: method,
            target: target,
            pathOnly: pathOnly,
            httpVersion: httpVersion,
            headers: headers,
            leftover: leftover
        )
    }

    private static func parseCookiePairs(_ headerValues: [String]) -> [(name: String, value: String)] {
        var out: [(String, String)] = []
        for line in headerValues {
            for part in line.split(separator: ";") {
                let trimmed = part.trimmingCharacters(in: .whitespaces)
                guard let eq = trimmed.firstIndex(of: "=") else { continue }
                let name = String(trimmed[..<eq]).trimmingCharacters(in: .whitespaces)
                let val = String(trimmed[trimmed.index(after: eq)...]).trimmingCharacters(in: .whitespaces)
                if !name.isEmpty {
                    out.append((name, val))
                }
            }
        }
        return out
    }

    private static func parseCookieHeader(_ headerValues: [String]) -> [String: String] {
        var map: [String: String] = [:]
        for (k, v) in parseCookiePairs(headerValues) {
            map[k] = v
        }
        return map
    }

    private static func isOfflineHTMLCandidate(_ req: ParsedHTTPRequest) -> Bool {
        let path = req.pathOnly
        if path.hasPrefix("/__agy/") || path.hasPrefix("/api/") || path.hasPrefix("/exa.") || hasStaticExtension(path) {
            return false
        }
        if let dest = req.header("Sec-Fetch-Dest")?.lowercased(), dest != "document" {
            return false
        }
        if let mode = req.header("Sec-Fetch-Mode")?.lowercased(), mode != "navigate" {
            return false
        }
        return (req.header("Accept") ?? "").lowercased().contains("text/html")
    }

    private static func isLANHost(_ rawHost: String) -> Bool {
        let host = rawHost.lowercased()
        if host.hasPrefix("192.168.") || host.hasPrefix("10.") || host == "localhost" || host == "127.0.0.1" || host.hasSuffix(".local") {
            return true
        }
        if host.hasPrefix("172.") {
            let parts = host.split(separator: ".")
            if parts.count == 4, let second = Int(parts[1]), (16...31).contains(second) {
                return true
            }
        }
        return false
    }

    private static func hasStaticExtension(_ path: String) -> Bool {
        let ext = (path as NSString).pathExtension.lowercased()
        return !ext.isEmpty && ext != "html"
    }

    private static func reasonPhrase(for status: Int) -> String {
        switch status {
        case 101: return "Switching Protocols"
        case 200: return "OK"
        case 201: return "Created"
        case 204: return "No Content"
        case 206: return "Partial Content"
        case 301: return "Moved Permanently"
        case 302: return "Found"
        case 303: return "See Other"
        case 304: return "Not Modified"
        case 307: return "Temporary Redirect"
        case 308: return "Permanent Redirect"
        case 400: return "Bad Request"
        case 401: return "Unauthorized"
        case 403: return "Forbidden"
        case 404: return "Not Found"
        case 405: return "Method Not Allowed"
        case 429: return "Too Many Requests"
        case 500: return "Internal Server Error"
        case 502: return "Bad Gateway"
        case 503: return "Service Unavailable"
        case 504: return "Gateway Timeout"
        default: return HTTPURLResponse.localizedString(forStatusCode: status).capitalized
        }
    }

    private static func rewriteLocation(_ location: String, upstreamOrigin: String) -> String {
        if location.lowercased().hasPrefix(upstreamOrigin.lowercased()) {
            let rest = String(location.dropFirst(upstreamOrigin.count))
            return rest.hasPrefix("/") ? rest : "/\(rest)"
        }
        return location
    }

    private static func rewriteCORSOrigin(_ value: String, upstreamOrigin: String, localOrigin: String) -> String {
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.caseInsensitiveCompare(upstreamOrigin) == .orderedSame {
            return localOrigin
        }
        return value
    }

    private static func rewriteCSPOrigins(_ value: String, upstreamOrigin: String, localOrigin: String) -> String {
        var out = value
        out = out.replacingOccurrences(of: upstreamOrigin, with: localOrigin, options: [.caseInsensitive])
        let lowerUp = upstreamOrigin.lowercased()
        let upWS: String?
        if lowerUp.hasPrefix("https://") {
            upWS = "wss://" + upstreamOrigin.dropFirst("https://".count)
        } else if lowerUp.hasPrefix("http://") {
            upWS = "ws://" + upstreamOrigin.dropFirst("http://".count)
        } else {
            upWS = nil
        }
        if let upWS {
            let localWS = localOrigin.lowercased().hasPrefix("https://")
                ? "wss://" + localOrigin.dropFirst("https://".count)
                : "ws://" + localOrigin.dropFirst("http://".count)
            out = out.replacingOccurrences(of: upWS, with: localWS, options: [.caseInsensitive])
        }
        return out
    }

    private static func stringHeaderDictionary(from fields: [AnyHashable: Any]) -> [String: String] {
        var dict: [String: String] = [:]
        for (k, v) in fields {
            dict[String(describing: k)] = String(describing: v)
        }
        return dict
    }

    private static func enqueueSend(_ data: Data, on conn: NWConnection) {
        conn.send(content: data, completion: .contentProcessed { _ in })
    }

    private static func sendAll(_ data: Data, on conn: NWConnection) async throws {
        try await withCheckedThrowingContinuation { cont in
            let once = OnceContinuation<Void, Error>(cont)
            conn.send(content: data, completion: .contentProcessed { err in
                if let err {
                    once.resume(throwing: err)
                } else {
                    once.resume(returning: ())
                }
            })
        }
    }

    private static func sendSimpleResponse(
        on conn: NWConnection,
        status: Int,
        reason: String,
        body: String,
        close: Bool
    ) async {
        let data = Data(body.utf8)
        let header = "HTTP/1.1 \(status) \(reason)\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: \(data.count)\r\nConnection: \(close ? "close" : "keep-alive")\r\n\r\n"
        var packet = Data(header.utf8)
        packet.append(data)
        try? await sendAll(packet, on: conn)
    }

    private static func sendBufferedResponse(
        on conn: NWConnection,
        status: Int,
        reason: String,
        contentType: String,
        cacheControl: String,
        body: Data?,
        contentLength: Int,
        close: Bool
    ) async -> Bool {
        let header = "HTTP/1.1 \(status) \(reason)\r\nContent-Type: \(contentType)\r\nCache-Control: \(cacheControl)\r\nContent-Length: \(contentLength)\r\nConnection: \(close ? "close" : "keep-alive")\r\n\r\n"
        var packet = Data(header.utf8)
        if let body {
            packet.append(body)
        }
        do {
            try await sendAll(packet, on: conn)
            return true
        } catch {
            return false
        }
    }
}
