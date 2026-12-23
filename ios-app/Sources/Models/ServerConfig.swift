import Foundation

enum RouteKind: String, Codable {
    case lan
    case publicDomain

    var displayName: String {
        switch self {
        case .lan: return "局域网直连"
        case .publicDomain: return "公网域名"
        }
    }
}

struct RouteProbeResult: Identifiable, Equatable {
    var id: String { origin }
    let origin: String
    let kind: RouteKind
    let reachable: Bool
    let latencyMs: Int?

    var displayHost: String {
        origin
            .replacingOccurrences(of: "https://", with: "")
            .replacingOccurrences(of: "http://", with: "")
    }
}

struct ServerConfig: Codable, Equatable {
    var publicURL: String = ""
    var lanURLs: [String] = []
    /// User-entered / QR-scanned LAN addresses that auto-discovery must never prune.
    var manualLANURLs: [String] = []
    var preferLAN: Bool = true
    var offlineModeEnabled: Bool = true
    var pushEnabled: Bool = true
    var liveActivityEnabled: Bool = true
    var lastActiveOrigin: String?

    init(
        publicURL: String = "",
        lanURLs: [String] = [],
        manualLANURLs: [String] = [],
        preferLAN: Bool = true,
        offlineModeEnabled: Bool = true,
        pushEnabled: Bool = true,
        liveActivityEnabled: Bool = true,
        lastActiveOrigin: String? = nil
    ) {
        self.publicURL = publicURL
        self.lanURLs = lanURLs
        self.manualLANURLs = manualLANURLs
        self.preferLAN = preferLAN
        self.offlineModeEnabled = offlineModeEnabled
        self.pushEnabled = pushEnabled
        self.liveActivityEnabled = liveActivityEnabled
        self.lastActiveOrigin = lastActiveOrigin
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        publicURL = try c.decodeIfPresent(String.self, forKey: .publicURL) ?? ""
        lanURLs = try c.decodeIfPresent([String].self, forKey: .lanURLs) ?? []
        manualLANURLs = try c.decodeIfPresent([String].self, forKey: .manualLANURLs) ?? []
        preferLAN = try c.decodeIfPresent(Bool.self, forKey: .preferLAN) ?? true
        offlineModeEnabled = try c.decodeIfPresent(Bool.self, forKey: .offlineModeEnabled) ?? true
        pushEnabled = try c.decodeIfPresent(Bool.self, forKey: .pushEnabled) ?? true
        liveActivityEnabled = try c.decodeIfPresent(Bool.self, forKey: .liveActivityEnabled) ?? true
        lastActiveOrigin = try c.decodeIfPresent(String.self, forKey: .lastActiveOrigin)
    }

    var hasAnyRoute: Bool {
        !publicURL.isEmpty || !lanURLs.isEmpty
    }

    var allOrigins: [(origin: String, kind: RouteKind)] {
        var list: [(String, RouteKind)] = []
        var seen = Set<String>()
        for u in lanURLs {
            if let norm = Self.normalizeOrigin(u), !seen.contains(norm) {
                seen.insert(norm)
                list.append((norm, .lan))
            }
        }
        if let pub = Self.normalizeOrigin(publicURL), !seen.contains(pub) {
            seen.insert(pub)
            list.append((pub, .publicDomain))
        }
        return list
    }

    static func normalizeOrigin(_ raw: String) -> String? {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !s.isEmpty else { return nil }
        if !s.contains("://") {
            let lower = s.lowercased()
            let isLikelyLAN = lower.hasPrefix("192.168.")
                || lower.hasPrefix("10.")
                || lower.hasPrefix("172.")
                || lower.hasPrefix("100.")
                || lower.hasPrefix("127.")
                || lower.hasPrefix("localhost")
                || lower.contains(".local")
            s = (isLikelyLAN ? "http://" : "https://") + s
        }
        guard let comps = URLComponents(string: s),
              let scheme = comps.scheme?.lowercased(),
              (scheme == "http" || scheme == "https"),
              let host = comps.host, !host.isEmpty else {
            return nil
        }
        var result = "\(scheme)://\(host)"
        if let port = comps.port {
            let isDefaultPort = (scheme == "http" && port == 80) || (scheme == "https" && port == 443)
            if !isDefaultPort {
                result += ":\(port)"
            }
        }
        return result
    }

    func routeKind(for origin: String) -> RouteKind {
        let norm = Self.normalizeOrigin(origin) ?? origin
        if lanURLs.contains(where: { $0.caseInsensitiveCompare(norm) == .orderedSame }) {
            return .lan
        }
        if !publicURL.isEmpty && publicURL.caseInsensitiveCompare(norm) == .orderedSame {
            return .publicDomain
        }
        return Self.isLANOrigin(norm) ? .lan : .publicDomain
    }

    static func isLANOrigin(_ origin: String) -> Bool {
        guard let host = URLComponents(string: origin)?.host?.lowercased() else { return false }
        return host.hasPrefix("192.168.")
            || host.hasPrefix("10.")
            || host.hasPrefix("172.")
            || host.hasPrefix("100.")
            || host == "localhost"
            || host == "127.0.0.1"
            || host.hasSuffix(".local")
    }

    private static let storageKey = "agy_mobile_server_config_v1"

    static func load() -> ServerConfig {
        guard let data = UserDefaults.standard.data(forKey: storageKey),
              let cfg = try? JSONDecoder().decode(ServerConfig.self, from: data) else {
            return ServerConfig()
        }
        return cfg
    }

    func save() {
        if let data = try? JSONEncoder().encode(self) {
            UserDefaults.standard.set(data, forKey: Self.storageKey)
        }
    }
}
