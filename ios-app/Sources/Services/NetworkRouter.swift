import Foundation

enum NetworkRouter {
    private struct PingResponse: Decodable {
        let ok: Bool?
    }

    static func probe(origin: String, kind: RouteKind, timeout: TimeInterval) async -> RouteProbeResult {
        guard let url = URL(string: origin + "/__agy/api/powertools/ping") else {
            return RouteProbeResult(origin: origin, kind: kind, reachable: false, latencyMs: nil)
        }
        let cfg = URLSessionConfiguration.ephemeral
        cfg.waitsForConnectivity = false
        cfg.timeoutIntervalForRequest = timeout
        cfg.timeoutIntervalForResource = timeout + 0.35
        cfg.requestCachePolicy = .reloadIgnoringLocalAndRemoteCacheData
        let session = URLSession(configuration: cfg)
        defer { session.invalidateAndCancel() }

        var req = URLRequest(url: url)
        req.httpMethod = "GET"
        req.timeoutInterval = timeout

        let started = CFAbsoluteTimeGetCurrent()
        do {
            let (data, resp) = try await session.data(for: req)
            let elapsed = max(1, Int(((CFAbsoluteTimeGetCurrent() - started) * 1000.0).rounded()))
            guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else {
                return RouteProbeResult(origin: origin, kind: kind, reachable: false, latencyMs: nil)
            }
            if let decoded = try? JSONDecoder().decode(PingResponse.self, from: data), decoded.ok == true {
                return RouteProbeResult(origin: origin, kind: kind, reachable: true, latencyMs: elapsed)
            }
            return RouteProbeResult(origin: origin, kind: kind, reachable: true, latencyMs: elapsed)
        } catch {
            return RouteProbeResult(origin: origin, kind: kind, reachable: false, latencyMs: nil)
        }
    }

    static func findBestRoute(config: ServerConfig) async -> (selected: RouteProbeResult?, results: [RouteProbeResult]) {
        let targets = config.allOrigins
        guard !targets.isEmpty else { return (nil, []) }

        let results: [RouteProbeResult] = await withTaskGroup(of: RouteProbeResult.self) { group in
            for item in targets {
                let isHTTPSLAN = item.kind == .lan && item.origin.lowercased().hasPrefix("https://")
                let timeout: TimeInterval = item.kind == .lan ? (isHTTPSLAN ? 0.9 : 0.6) : 2.5
                group.addTask {
                    await probe(origin: item.origin, kind: item.kind, timeout: timeout)
                }
            }
            var collected: [RouteProbeResult] = []
            for await r in group {
                collected.append(r)
            }
            return collected
        }

        // Preserve stable display order: LAN first (HTTPS LAN ahead of HTTP LAN,
        // then fastest), then Public.
        let ordered = results.sorted { a, b in
            if a.kind != b.kind {
                return a.kind == .lan
            }
            if a.reachable != b.reachable {
                return a.reachable
            }
            let aHTTPS = a.origin.lowercased().hasPrefix("https://")
            let bHTTPS = b.origin.lowercased().hasPrefix("https://")
            if a.kind == .lan && aHTTPS != bHTTPS {
                return aHTTPS
            }
            return (a.latencyMs ?? Int.max) < (b.latencyMs ?? Int.max)
        }

        let reachableLAN = ordered.filter { $0.kind == .lan && $0.reachable }
        let reachablePublic = ordered.first { $0.kind == .publicDomain && $0.reachable }

        let chosen: RouteProbeResult?
        if config.preferLAN, let bestLAN = reachableLAN.first {
            chosen = bestLAN
        } else if let pub = reachablePublic {
            chosen = pub
        } else if let anyLAN = reachableLAN.first {
            chosen = anyLAN
        } else {
            chosen = nil
        }

        return (chosen, ordered)
    }
}
