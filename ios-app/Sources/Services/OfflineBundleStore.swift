import CryptoKit
import Foundation

struct MobileManifest: Codable, Equatable {
    let schemaVersion: Int
    let bundleVersion: String
    let cacheKey: String
    let mainJsPath: String
    let mainJsEtag: String
    let htmlHash: String
    let csrfToken: String
    let preloadPaths: [String]
}

struct OfflineBundleMeta: Codable, Equatable {
    var activeVersion: String?
    var pendingVersion: String?
    var csrfToken: String?
    var lastCheckedAt: Date?
}

struct CachedAssetResponse {
    let body: Data
    let contentType: String
    let statusCode: Int
}

enum BundleSyncResult: Equatable {
    case upToDate
    case csrfUpdated
    case installedFirstTime(version: String)
    case updateReady(version: String)
    case unsupportedServer
    case unauthorized
    case failed(String)
}

private final class BundleNoRedirectDelegate: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }
}

private struct CachedAssetMeta: Codable {
    let contentType: String
}

/// Manages A/B-slotted offline frontend bundles on disk so the local loopback
/// gateway serves index.html, /main.js, scripts, styles, fonts, and i18n assets
/// instantaneously across cold launches while staging updates safely in a B-slot.
final class OfflineBundleStore: @unchecked Sendable {
    static let maxWriteThroughBytes = 32 * 1024 * 1024
    static let manifestPath = "/__agy/api/mobile/manifest"

    private let rootURL: URL
    private let slotsURL: URL
    private let metaURL: URL
    private let fm = FileManager.default
    private let lock = NSLock()
    private let ioQueue = DispatchQueue(label: "com.antigravity.offlinebundle.io")

    private var meta: OfflineBundleMeta
    private var htmlCacheVersion: String?
    private var htmlCacheData: Data?
    private var activeSyncTask: Task<BundleSyncResult, Never>?

    private let noRedirectDelegate = BundleNoRedirectDelegate()
    private lazy var urlSession: URLSession = {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.timeoutIntervalForRequest = 20
        cfg.timeoutIntervalForResource = 120
        cfg.httpShouldSetCookies = false
        cfg.httpCookieAcceptPolicy = .never
        cfg.requestCachePolicy = .reloadIgnoringLocalCacheData
        return URLSession(configuration: cfg, delegate: noRedirectDelegate, delegateQueue: nil)
    }()

    private static let exactCacheablePaths: Set<String> = [
        "/main.js",
        "/__agy/powertools/client.js",
        "/__agy/powertools/i18n.js",
        "/__agy/powertools/zh-tw.js",
        "/__agy/api/powertools/locale",
        "/__agy/push/client.js",
        "/__agy/custom-plugins/loader.js",
    ]

    private static let cacheableExtensions: Set<String> = [
        "js", "mjs", "css",
        "woff2", "woff", "ttf", "otf",
        "svg", "png", "jpg", "jpeg", "webp", "ico",
        "wasm", "mp3", "webmanifest",
    ]

    init(rootDirectory: URL? = nil) {
        let base: URL
        if let rootDirectory {
            base = rootDirectory
        } else {
            let appSupport = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
                ?? FileManager.default.temporaryDirectory
            base = appSupport.appendingPathComponent("OfflineWebBundles", isDirectory: true)
        }
        self.rootURL = base
        self.slotsURL = base.appendingPathComponent("slots", isDirectory: true)
        self.metaURL = base.appendingPathComponent("meta.json", isDirectory: false)
        self.meta = OfflineBundleMeta()

        ensureDirectories()
        loadMetaAndAutoPromote()
    }

    // MARK: - Public Read APIs

    var hasActiveBundle: Bool {
        let v = lock.withLock { meta.activeVersion }
        guard let v, Self.isSafeVersion(v) else { return false }
        return fm.fileExists(atPath: indexHTMLURL(for: v).path)
    }

    var activeVersion: String? {
        lock.withLock { meta.activeVersion }
    }

    var pendingVersion: String? {
        lock.withLock { meta.pendingVersion }
    }

    var lastCheckedAt: Date? {
        lock.withLock { meta.lastCheckedAt }
    }

    func cachedHTML() -> Data? {
        let lookup: (ver: String?, cached: Data?) = lock.withLock {
            guard let ver = meta.activeVersion, Self.isSafeVersion(ver) else {
                return (nil, nil)
            }
            if htmlCacheVersion == ver, let cached = htmlCacheData {
                return (ver, cached)
            }
            return (ver, nil)
        }
        guard let ver = lookup.ver else { return nil }
        if let cached = lookup.cached { return cached }

        guard let data = try? Data(contentsOf: indexHTMLURL(for: ver)), !data.isEmpty else {
            return nil
        }

        lock.withLock {
            if meta.activeVersion == ver {
                htmlCacheVersion = ver
                htmlCacheData = data
            }
        }
        return data
    }

    func cachedAsset(forPathAndQuery pathAndQuery: String) -> CachedAssetResponse? {
        guard let ver = lock.withLock({ meta.activeVersion }), Self.isSafeVersion(ver) else {
            return nil
        }

        let filesDir = filesDirURL(for: ver)
        let canonicalKey = Self.sha256Hex(Self.assetCacheKey(for: pathAndQuery))
        let exactKey = Self.sha256Hex(pathAndQuery)
        let candidates = canonicalKey == exactKey ? [canonicalKey] : [canonicalKey, exactKey]

        for key in candidates {
            let bodyURL = filesDir.appendingPathComponent("\(key).body")
            let metaURL = filesDir.appendingPathComponent("\(key).meta")
            guard let body = try? Data(contentsOf: bodyURL), !body.isEmpty else {
                continue
            }
            var contentType = Self.guessContentType(for: pathAndQuery)
            if let metaData = try? Data(contentsOf: metaURL),
               let decoded = try? JSONDecoder().decode(CachedAssetMeta.self, from: metaData),
               !decoded.contentType.isEmpty {
                contentType = decoded.contentType
            }
            return CachedAssetResponse(body: body, contentType: contentType, statusCode: 200)
        }
        return nil
    }

    func shouldCacheStaticAsset(path: String) -> Bool {
        if Self.exactCacheablePaths.contains(path) {
            return true
        }
        if path.hasPrefix("/__agy/custom-plugins/file/") {
            return true
        }
        if path.hasPrefix("/__agy/api/")
            || path.hasPrefix("/__agy/sidecar/")
            || path.hasPrefix("/__agy/login")
            || path.hasPrefix("/__agy/handoff")
            || path == "/connect-websocket"
            || path == "/sw.js" {
            return false
        }
        let ext = (path as NSString).pathExtension.lowercased()
        return Self.cacheableExtensions.contains(ext)
    }

    func storeWriteThroughAsset(pathAndQuery: String, body: Data, contentType: String) {
        guard !body.isEmpty, body.count <= Self.maxWriteThroughBytes else { return }
        if contentType.lowercased().contains("text/html") { return }

        guard let ver = lock.withLock({ meta.activeVersion }), Self.isSafeVersion(ver) else {
            return
        }

        let cleanCT = contentType.isEmpty ? Self.guessContentType(for: pathAndQuery) : contentType
        ioQueue.async { [weak self] in
            guard let self else { return }
            self.writeAsset(version: ver, pathAndQuery: pathAndQuery, body: body, contentType: cleanCT)
        }
    }

    func diskUsageBytes() -> Int64 {
        guard let enumerator = fm.enumerator(
            at: slotsURL,
            includingPropertiesForKeys: [.isRegularFileKey, .fileSizeKey],
            options: [.skipsHiddenFiles]
        ) else {
            return 0
        }
        var total: Int64 = 0
        for case let fileURL as URL in enumerator {
            if let values = try? fileURL.resourceValues(forKeys: [.isRegularFileKey, .fileSizeKey]),
               values.isRegularFile == true,
               let size = values.fileSize {
                total += Int64(size)
            }
        }
        return total
    }

    // MARK: - Slot Lifecycle

    @discardableResult
    func activatePendingVersion() -> Bool {
        let promoted: (pending: String, snapshot: OfflineBundleMeta)? = lock.withLock {
            guard let pending = meta.pendingVersion,
                  Self.isSafeVersion(pending),
                  fm.fileExists(atPath: indexHTMLURL(for: pending).path) else {
                return nil
            }
            meta.activeVersion = pending
            meta.pendingVersion = nil
            htmlCacheVersion = nil
            htmlCacheData = nil
            return (pending, meta)
        }
        guard let promoted else { return false }

        saveMeta(promoted.snapshot)
        pruneObsoleteSlots(keeping: [promoted.pending])
        return true
    }

    func clearAll() {
        let snapshot: OfflineBundleMeta = lock.withLock {
            meta = OfflineBundleMeta()
            htmlCacheVersion = nil
            htmlCacheData = nil
            return meta
        }

        try? fm.removeItem(at: slotsURL)
        ensureDirectories()
        saveMeta(snapshot)
    }

    // MARK: - Manifest Sync

    func syncIfNeeded(upstreamOrigin: String, sessionToken: String?) async -> BundleSyncResult {
        let (task, isOwner): (Task<BundleSyncResult, Never>, Bool) = lock.withLock {
            if let existing = activeSyncTask {
                return (existing, false)
            }
            let created = Task<BundleSyncResult, Never> { [weak self] in
                guard let self else { return .failed("deallocated") }
                return await self.performSync(upstreamOrigin: upstreamOrigin, sessionToken: sessionToken)
            }
            activeSyncTask = created
            return (created, true)
        }

        let result = await task.value

        if isOwner {
            lock.withLock {
                activeSyncTask = nil
            }
        }
        return result
    }

    private func performSync(upstreamOrigin: String, sessionToken: String?) async -> BundleSyncResult {
        guard let manifestURL = URL(string: upstreamOrigin + Self.manifestPath) else {
            return .failed("invalid_upstream")
        }

        var req = URLRequest(url: manifestURL)
        req.httpMethod = "GET"
        req.timeoutInterval = 10
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if let sessionToken, !sessionToken.isEmpty {
            req.setValue("agy_session=\(sessionToken)", forHTTPHeaderField: "Cookie")
        }

        let manifest: MobileManifest
        do {
            let (data, resp) = try await urlSession.data(for: req)
            guard let http = resp as? HTTPURLResponse else {
                return .failed("invalid_response")
            }
            if http.statusCode == 401 {
                return .unauthorized
            }
            if http.statusCode == 404 {
                return .unsupportedServer
            }
            guard http.statusCode == 200 else {
                return .failed("http_\(http.statusCode)")
            }
            manifest = try JSONDecoder().decode(MobileManifest.self, from: data)
        } catch {
            return .failed(error.localizedDescription)
        }

        guard Self.isSafeVersion(manifest.bundleVersion) else {
            return .failed("invalid_bundle_version")
        }

        let checkSnapshot: (curActive: String?, curPending: String?, curCSRF: String?, metaAfterCheck: OfflineBundleMeta) = lock.withLock {
            meta.lastCheckedAt = Date()
            return (meta.activeVersion, meta.pendingVersion, meta.csrfToken, meta)
        }
        let curActive = checkSnapshot.curActive
        let curPending = checkSnapshot.curPending
        let curCSRF = checkSnapshot.curCSRF
        saveMeta(checkSnapshot.metaAfterCheck)

        // Active version matches: backfill any missing stylesheets and patch CSRF token if rotated.
        if curActive == manifest.bundleVersion, fm.fileExists(atPath: indexHTMLURL(for: manifest.bundleVersion).path) {
            await backfillMissingStylesheets(version: manifest.bundleVersion, upstreamOrigin: upstreamOrigin, sessionToken: sessionToken)
            if !manifest.csrfToken.isEmpty && manifest.csrfToken != curCSRF {
                if patchCSRFToken(version: manifest.bundleVersion, token: manifest.csrfToken) {
                    let updated: OfflineBundleMeta = lock.withLock {
                        meta.csrfToken = manifest.csrfToken
                        htmlCacheVersion = nil
                        htmlCacheData = nil
                        return meta
                    }
                    saveMeta(updated)
                    return .csrfUpdated
                }
            }
            return .upToDate
        }

        // Pending B-slot already downloaded and intact.
        if curPending == manifest.bundleVersion, fm.fileExists(atPath: indexHTMLURL(for: manifest.bundleVersion).path) {
            return .updateReady(version: manifest.bundleVersion)
        }

        // Stage download into isolated temporary directory.
        let stagingURL = slotsURL.appendingPathComponent("\(manifest.bundleVersion).tmp", isDirectory: true)
        let finalURL = slotURL(for: manifest.bundleVersion)
        let stagingFilesURL = stagingURL.appendingPathComponent("files", isDirectory: true)

        try? fm.removeItem(at: stagingURL)
        do {
            try fm.createDirectory(at: stagingFilesURL, withIntermediateDirectories: true)
        } catch {
            return .failed("mkdir_failed")
        }

        var paths = manifest.preloadPaths.isEmpty ? ["/", manifest.mainJsPath] : manifest.preloadPaths
        var seenPaths = Set(paths)
        var gotHTML = false
        var gotMainJS = false
        var idx = 0

        while idx < paths.count {
            let path = paths[idx]
            idx += 1
            guard path.hasPrefix("/"), !path.hasPrefix("//"),
                  let url = URL(string: upstreamOrigin + path) else {
                continue
            }
            var assetReq = URLRequest(url: url)
            assetReq.httpMethod = "GET"
            assetReq.timeoutInterval = (path == manifest.mainJsPath || path == "/main.js") ? 90 : 20
            assetReq.setValue("gzip", forHTTPHeaderField: "Accept-Encoding")
            assetReq.setValue(path == "/" ? "text/html" : "*/*", forHTTPHeaderField: "Accept")
            if let sessionToken, !sessionToken.isEmpty {
                assetReq.setValue("agy_session=\(sessionToken)", forHTTPHeaderField: "Cookie")
            }

            do {
                let (data, resp) = try await urlSession.data(for: assetReq)
                guard let http = resp as? HTTPURLResponse else { continue }
                if http.statusCode == 401 {
                    try? fm.removeItem(at: stagingURL)
                    return .unauthorized
                }
                guard http.statusCode == 200 else {
                    if path == "/" || path == manifest.mainJsPath {
                        try? fm.removeItem(at: stagingURL)
                        return .failed("asset_http_\(http.statusCode)")
                    }
                    continue
                }
                let contentType = http.value(forHTTPHeaderField: "Content-Type") ?? Self.guessContentType(for: path)

                if path == "/" {
                    guard contentType.lowercased().contains("text/html"),
                          let htmlStr = String(data: data, encoding: .utf8),
                          htmlStr.contains("__APP_CONFIG__") else {
                        try? fm.removeItem(at: stagingURL)
                        return .failed("invalid_html")
                    }
                    let htmlFile = stagingURL.appendingPathComponent("index.html", isDirectory: false)
                    try data.write(to: htmlFile, options: .atomic)
                    gotHTML = true
                    // Dynamically preload all same-origin stylesheets referenced by index.html
                    // so cold launches never render unstyled HTML during weak network or switches.
                    for cssPath in Self.extractStylesheetPaths(from: htmlStr) where !seenPaths.contains(cssPath) {
                        seenPaths.insert(cssPath)
                        paths.append(cssPath)
                    }
                } else {
                    let isMain = (path == manifest.mainJsPath || path.hasPrefix("/main.js"))
                    if isMain {
                        if contentType.lowercased().contains("text/html") || data.count <= 256 {
                            try? fm.removeItem(at: stagingURL)
                            return .failed("invalid_main_js")
                        }
                        gotMainJS = true
                    } else if contentType.lowercased().contains("text/html") || data.isEmpty || data.count > Self.maxWriteThroughBytes {
                        continue
                    }

                    let hash = Self.sha256Hex(Self.assetCacheKey(for: path))
                    let bodyFile = stagingFilesURL.appendingPathComponent("\(hash).body", isDirectory: false)
                    let metaFile = stagingFilesURL.appendingPathComponent("\(hash).meta", isDirectory: false)
                    try data.write(to: bodyFile, options: .atomic)
                    let metaData = try JSONEncoder().encode(CachedAssetMeta(contentType: contentType))
                    try metaData.write(to: metaFile, options: .atomic)
                }
            } catch {
                if path == "/" || path == manifest.mainJsPath {
                    try? fm.removeItem(at: stagingURL)
                    return .failed(error.localizedDescription)
                }
            }
        }

        guard gotHTML && gotMainJS else {
            try? fm.removeItem(at: stagingURL)
            return .failed("incomplete_bundle")
        }

        do {
            try? fm.removeItem(at: finalURL)
            try fm.moveItem(at: stagingURL, to: finalURL)
        } catch {
            try? fm.removeItem(at: stagingURL)
            return .failed("promote_move_failed")
        }

        let commit: (isFirstInstall: Bool, updated: OfflineBundleMeta, keep: Set<String>) = lock.withLock {
            if meta.activeVersion == nil {
                meta.activeVersion = manifest.bundleVersion
                meta.pendingVersion = nil
                meta.csrfToken = manifest.csrfToken
                htmlCacheVersion = nil
                htmlCacheData = nil
                return (true, meta, [manifest.bundleVersion])
            } else {
                meta.pendingVersion = manifest.bundleVersion
                let keep = Set([meta.activeVersion, manifest.bundleVersion].compactMap { $0 })
                return (false, meta, keep)
            }
        }
        saveMeta(commit.updated)
        pruneObsoleteSlots(keeping: commit.keep)
        return commit.isFirstInstall
            ? .installedFirstTime(version: manifest.bundleVersion)
            : .updateReady(version: manifest.bundleVersion)
    }

    // MARK: - Internal Helpers

    private func ensureDirectories() {
        try? fm.createDirectory(at: slotsURL, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        var mutableRoot = rootURL
        try? mutableRoot.setResourceValues(values)
    }

    private func slotURL(for version: String) -> URL {
        slotsURL.appendingPathComponent(version, isDirectory: true)
    }

    private func indexHTMLURL(for version: String) -> URL {
        slotURL(for: version).appendingPathComponent("index.html", isDirectory: false)
    }

    private func filesDirURL(for version: String) -> URL {
        slotURL(for: version).appendingPathComponent("files", isDirectory: true)
    }

    private func loadMetaAndAutoPromote() {
        if let data = try? Data(contentsOf: metaURL),
           let decoded = try? JSONDecoder().decode(OfflineBundleMeta.self, from: data) {
            meta = decoded
        }

        var dirty = false
        if let pending = meta.pendingVersion,
           Self.isSafeVersion(pending),
           fm.fileExists(atPath: indexHTMLURL(for: pending).path) {
            meta.activeVersion = pending
            meta.pendingVersion = nil
            dirty = true
        }
        if let active = meta.activeVersion,
           (!Self.isSafeVersion(active) || !fm.fileExists(atPath: indexHTMLURL(for: active).path)) {
            meta.activeVersion = nil
            dirty = true
        }
        if dirty {
            saveMeta(meta)
        }
        let keep = Set([meta.activeVersion, meta.pendingVersion].compactMap { $0 })
        pruneObsoleteSlots(keeping: keep)
    }

    private func saveMeta(_ snapshot: OfflineBundleMeta) {
        if let data = try? JSONEncoder().encode(snapshot) {
            try? data.write(to: metaURL, options: .atomic)
        }
    }

    private func backfillMissingStylesheets(version: String, upstreamOrigin: String, sessionToken: String?) async {
        guard let htmlData = try? Data(contentsOf: indexHTMLURL(for: version)),
              let htmlStr = String(data: htmlData, encoding: .utf8) else {
            return
        }
        let dir = filesDirURL(for: version)
        for cssPath in Self.extractStylesheetPaths(from: htmlStr) {
            let hash = Self.sha256Hex(Self.assetCacheKey(for: cssPath))
            let bodyURL = dir.appendingPathComponent("\(hash).body", isDirectory: false)
            if fm.fileExists(atPath: bodyURL.path) {
                continue
            }
            guard let url = URL(string: upstreamOrigin + cssPath) else { continue }
            var req = URLRequest(url: url)
            req.httpMethod = "GET"
            req.timeoutInterval = 20
            req.setValue("gzip", forHTTPHeaderField: "Accept-Encoding")
            req.setValue("text/css,*/*;q=0.1", forHTTPHeaderField: "Accept")
            if let sessionToken, !sessionToken.isEmpty {
                req.setValue("agy_session=\(sessionToken)", forHTTPHeaderField: "Cookie")
            }
            guard let (data, resp) = try? await urlSession.data(for: req),
                  let http = resp as? HTTPURLResponse,
                  http.statusCode == 200,
                  !data.isEmpty,
                  data.count <= Self.maxWriteThroughBytes else {
                continue
            }
            let contentType = http.value(forHTTPHeaderField: "Content-Type") ?? Self.guessContentType(for: cssPath)
            guard !contentType.lowercased().contains("text/html") else { continue }
            writeAsset(version: version, pathAndQuery: cssPath, body: data, contentType: contentType)
        }
    }

    private func writeAsset(version: String, pathAndQuery: String, body: Data, contentType: String) {
        let dir = filesDirURL(for: version)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        let hash = Self.sha256Hex(Self.assetCacheKey(for: pathAndQuery))
        let bodyURL = dir.appendingPathComponent("\(hash).body", isDirectory: false)
        let metaURL = dir.appendingPathComponent("\(hash).meta", isDirectory: false)
        try? body.write(to: bodyURL, options: .atomic)
        if let metaData = try? JSONEncoder().encode(CachedAssetMeta(contentType: contentType)) {
            try? metaData.write(to: metaURL, options: .atomic)
        }
    }

    private func patchCSRFToken(version: String, token: String) -> Bool {
        let fileURL = indexHTMLURL(for: version)
        guard let data = try? Data(contentsOf: fileURL),
              let html = String(data: data, encoding: .utf8),
              html.contains("__APP_CONFIG__"),
              let jsonTokenData = try? JSONEncoder().encode(token),
              let jsonToken = String(data: jsonTokenData, encoding: .utf8) else {
            return false
        }
        guard let regex = try? NSRegularExpression(pattern: #""csrfToken"\s*:\s*"(?:\\.|[^"\\])*""#) else {
            return false
        }
        let range = NSRange(html.startIndex..<html.endIndex, in: html)
        guard let match = regex.firstMatch(in: html, range: range),
              let swiftRange = Range(match.range, in: html) else {
            return false
        }
        let updated = html.replacingCharacters(in: swiftRange, with: "\"csrfToken\":\(jsonToken)")
        guard let updatedData = updated.data(using: .utf8) else { return false }
        do {
            try updatedData.write(to: fileURL, options: .atomic)
            return true
        } catch {
            return false
        }
    }

    private func pruneObsoleteSlots(keeping: Set<String>) {
        guard let items = try? fm.contentsOfDirectory(at: slotsURL, includingPropertiesForKeys: nil) else {
            return
        }
        for url in items {
            let name = url.lastPathComponent
            if !keeping.contains(name) {
                try? fm.removeItem(at: url)
            }
        }
    }

    private static func isSafeVersion(_ version: String) -> Bool {
        guard !version.isEmpty, version.count <= 64 else { return false }
        return version.range(of: #"^[A-Za-z0-9._-]+$"#, options: .regularExpression) != nil
            && !version.contains("..")
    }

    static func extractStylesheetPaths(from html: String) -> [String] {
        guard let linkRegex = try? NSRegularExpression(pattern: #"<link\b[^>]*>"#, options: [.caseInsensitive]),
              let relRegex = try? NSRegularExpression(pattern: #"\brel\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+))"#, options: [.caseInsensitive]),
              let hrefRegex = try? NSRegularExpression(pattern: #"\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+))"#, options: [.caseInsensitive]) else {
            return []
        }
        let fullRange = NSRange(html.startIndex..<html.endIndex, in: html)
        var seen = Set<String>()
        var result: [String] = []
        for match in linkRegex.matches(in: html, range: fullRange) {
            guard let tagRange = Range(match.range, in: html) else { continue }
            let tag = String(html[tagRange])
            let tr = NSRange(tag.startIndex..<tag.endIndex, in: tag)
            guard let relMatch = relRegex.firstMatch(in: tag, range: tr),
                  let hrefMatch = hrefRegex.firstMatch(in: tag, range: tr) else {
                continue
            }
            let relVal = Self.firstCapture(in: tag, match: relMatch).lowercased()
            let relTokens = relVal.split(whereSeparator: { $0.isWhitespace })
            guard relTokens.contains("stylesheet") else { continue }
            let href = Self.firstCapture(in: tag, match: hrefMatch).trimmingCharacters(in: .whitespacesAndNewlines)
            guard href.hasPrefix("/"), !href.hasPrefix("//"), !href.hasPrefix("/__agy/api/") else {
                continue
            }
            if !seen.contains(href) {
                seen.insert(href)
                result.append(href)
            }
        }
        return result
    }

    private static func firstCapture(in text: String, match: NSTextCheckingResult) -> String {
        for idx in 1..<match.numberOfRanges {
            let r = match.range(at: idx)
            if r.location != NSNotFound, let sr = Range(r, in: text) {
                return String(text[sr])
            }
        }
        return ""
    }

    private static func assetCacheKey(for pathAndQuery: String) -> String {
        let pathOnly = pathAndQuery.split(separator: "?", maxSplits: 1).first.map(String.init) ?? pathAndQuery
        if pathOnly == "/main.js" {
            // Each bundleVersion lives in an isolated slot directory, so deduplicate
            // /main.js across differing query strings (?agy=... vs ?v=...&agy=...).
            return "/main.js"
        }
        return pathAndQuery
    }

    private static func sha256Hex(_ input: String) -> String {
        let digest = SHA256.hash(data: Data(input.utf8))
        return digest.map { String(format: "%02x", $0) }.joined()
    }

    private static func guessContentType(for pathAndQuery: String) -> String {
        let pathOnly = pathAndQuery.split(separator: "?", maxSplits: 1).first.map(String.init) ?? pathAndQuery
        let ext = (pathOnly as NSString).pathExtension.lowercased()
        switch ext {
        case "js", "mjs": return "application/javascript; charset=utf-8"
        case "css": return "text/css; charset=utf-8"
        case "html": return "text/html; charset=utf-8"
        case "svg": return "image/svg+xml"
        case "png": return "image/png"
        case "jpg", "jpeg": return "image/jpeg"
        case "webp": return "image/webp"
        case "ico": return "image/x-icon"
        case "woff2": return "font/woff2"
        case "woff": return "font/woff"
        case "ttf": return "font/ttf"
        case "otf": return "font/otf"
        case "wasm": return "application/wasm"
        case "mp3": return "audio/mpeg"
        case "webmanifest": return "application/manifest+json"
        default: return "application/octet-stream"
        }
    }
}
