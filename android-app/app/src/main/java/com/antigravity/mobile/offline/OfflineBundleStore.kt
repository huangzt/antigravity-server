package com.antigravity.mobile.offline

import com.antigravity.mobile.model.AgyEndpoints
import com.antigravity.mobile.model.ServerConfig
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import java.util.concurrent.Executors
import java.util.zip.GZIPInputStream

data class MobileManifest(
    val schemaVersion: Int,
    val bundleVersion: String,
    val cacheKey: String,
    val mainJsPath: String,
    val mainJsEtag: String,
    val htmlHash: String,
    val csrfToken: String,
    val preloadPaths: List<String>,
)

data class OfflineBundleMeta(
    var activeVersion: String? = null,
    var pendingVersion: String? = null,
    var csrfToken: String? = null,
    var lastCheckedAtMs: Long? = null,
)

data class CachedAssetResponse(
    val body: ByteArray,
    val contentType: String,
    val statusCode: Int = 200,
)

sealed class BundleSyncResult {
    data object UpToDate : BundleSyncResult()
    data object CsrfUpdated : BundleSyncResult()
    data class InstalledFirstTime(val version: String) : BundleSyncResult()
    data class UpdateReady(val version: String) : BundleSyncResult()
    data object UnsupportedServer : BundleSyncResult()
    data object Unauthorized : BundleSyncResult()
    data class Failed(val reason: String) : BundleSyncResult()
}

/**
 * A/B 槽位离线前端资源管理器，对照 ios-app/Sources/Services/OfflineBundleStore.swift
 * （并已合入 /main.js query 去重、HTML 同源 CSS 动态预下载、已有槽位缺失 CSS 自动补齐）。
 *
 * 纯 JVM 实现（不依赖 android.*），便于在 JUnit 集成测试里直接验证。
 */
class OfflineBundleStore(private val rootDir: File) {
    private val slotsDir = File(rootDir, "slots")
    private val metaFile = File(rootDir, "meta.json")
    private val lock = Any()
    private val ioExecutor = Executors.newSingleThreadExecutor { r ->
        Thread(r, "agy-offline-bundle-io").apply { isDaemon = true }
    }
    private val syncScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private var meta = OfflineBundleMeta()
    private var htmlCacheVersion: String? = null
    private var htmlCacheData: ByteArray? = null
    private var activeSyncDeferred: CompletableDeferred<BundleSyncResult>? = null

    init {
        ensureDirectories()
        loadMetaAndAutoPromote()
    }

    // ---- 只读查询 ----

    val hasActiveBundle: Boolean
        get() {
            val v = synchronized(lock) { meta.activeVersion } ?: return false
            return isSafeVersion(v) && indexHtmlFile(v).exists()
        }

    val activeVersion: String?
        get() = synchronized(lock) { meta.activeVersion }

    val pendingVersion: String?
        get() = synchronized(lock) { meta.pendingVersion }

    val lastCheckedAtMs: Long?
        get() = synchronized(lock) { meta.lastCheckedAtMs }

    fun cachedHTML(): ByteArray? {
        val (ver, cached) = synchronized(lock) {
            val v = meta.activeVersion
            if (v == null || !isSafeVersion(v)) return null
            if (htmlCacheVersion == v && htmlCacheData != null) v to htmlCacheData else v to null
        }
        if (cached != null) return cached
        val file = indexHtmlFile(ver)
        val data = runCatching { file.readBytes() }.getOrNull()?.takeIf { it.isNotEmpty() } ?: return null
        synchronized(lock) {
            if (meta.activeVersion == ver) {
                htmlCacheVersion = ver
                htmlCacheData = data
            }
        }
        return data
    }

    fun cachedAsset(pathAndQuery: String): CachedAssetResponse? {
        val ver = synchronized(lock) { meta.activeVersion } ?: return null
        if (!isSafeVersion(ver)) return null
        val dir = filesDir(ver)
        val canonicalKey = sha256Hex(assetCacheKey(pathAndQuery))
        val exactKey = sha256Hex(pathAndQuery)
        val candidates = if (canonicalKey == exactKey) listOf(canonicalKey) else listOf(canonicalKey, exactKey)

        for (key in candidates) {
            val bodyFile = File(dir, "$key.body")
            val metaFile = File(dir, "$key.meta")
            if (!bodyFile.isFile) continue
            val body = runCatching { bodyFile.readBytes() }.getOrNull()?.takeIf { it.isNotEmpty() } ?: continue
            var contentType = guessContentType(pathAndQuery)
            val metaJson = runCatching { metaFile.readText(Charsets.UTF_8) }.getOrNull()
            if (!metaJson.isNullOrBlank()) {
                runCatching {
                    JSONObject(metaJson).optString("contentType", "").takeIf { it.isNotEmpty() }
                }.getOrNull()?.let { contentType = it }
            }
            return CachedAssetResponse(body = body, contentType = contentType, statusCode = 200)
        }
        return null
    }

    fun shouldCacheStaticAsset(path: String): Boolean {
        if (path in EXACT_CACHEABLE_PATHS) return true
        if (path.startsWith("/__agy/custom-plugins/file/")) return true
        if (path.startsWith("/__agy/api/") ||
            path.startsWith("/__agy/sidecar/") ||
            path.startsWith("/__agy/login") ||
            path.startsWith("/__agy/handoff") ||
            path == "/connect-websocket" ||
            path == "/sw.js"
        ) {
            return false
        }
        val dot = path.lastIndexOf('.')
        val slash = path.lastIndexOf('/')
        if (dot <= slash || dot == path.length - 1) return false
        return path.substring(dot + 1).lowercase() in CACHEABLE_EXTENSIONS
    }

    fun storeWriteThroughAsset(pathAndQuery: String, body: ByteArray, contentType: String) {
        if (body.isEmpty() || body.size > MAX_WRITE_THROUGH_BYTES) return
        if (contentType.lowercase().contains("text/html")) return
        val ver = synchronized(lock) { meta.activeVersion } ?: return
        if (!isSafeVersion(ver)) return
        val cleanCT = contentType.ifEmpty { guessContentType(pathAndQuery) }
        ioExecutor.execute {
            writeAsset(ver, pathAndQuery, body, cleanCT)
        }
    }

    fun diskUsageBytes(): Long {
        if (!slotsDir.exists()) return 0L
        var total = 0L
        slotsDir.walkTopDown().filter { it.isFile }.forEach { total += it.length() }
        return total
    }

    // ---- 槽位生命周期 ----

    fun activatePendingVersion(): Boolean {
        val (pending, snapshot) = synchronized(lock) {
            val p = meta.pendingVersion ?: return false
            if (!isSafeVersion(p) || !indexHtmlFile(p).isFile) return false
            meta.activeVersion = p
            meta.pendingVersion = null
            htmlCacheVersion = null
            htmlCacheData = null
            p to copyMeta(meta)
        }
        saveMeta(snapshot)
        pruneObsoleteSlots(setOf(pending))
        return true
    }

    fun clearAll() {
        val snapshot = synchronized(lock) {
            meta = OfflineBundleMeta()
            htmlCacheVersion = null
            htmlCacheData = null
            copyMeta(meta)
        }
        runCatching { slotsDir.deleteRecursively() }
        ensureDirectories()
        saveMeta(snapshot)
    }

    // ---- 清单同步（单飞） ----

    suspend fun syncIfNeeded(upstreamOrigin: String, sessionToken: String?): BundleSyncResult {
        val (deferred, isOwner) = synchronized(lock) {
            val existing = activeSyncDeferred
            if (existing != null) {
                existing to false
            } else {
                val created = CompletableDeferred<BundleSyncResult>()
                activeSyncDeferred = created
                created to true
            }
        }
        if (isOwner) {
            syncScope.launch {
                val result = try {
                    performSync(upstreamOrigin.trimEnd('/'), sessionToken)
                } catch (e: Throwable) {
                    BundleSyncResult.Failed(e.message ?: e.javaClass.simpleName)
                }
                synchronized(lock) {
                    if (activeSyncDeferred === deferred) activeSyncDeferred = null
                }
                deferred.complete(result)
            }
        }
        return deferred.await()
    }

    private fun performSync(upstreamOrigin: String, sessionToken: String?): BundleSyncResult {
        val manifestUrl = upstreamOrigin + AgyEndpoints.MOBILE_MANIFEST
        if (!ServerConfig.isCleartextAllowed(manifestUrl)) {
            return BundleSyncResult.Failed("cleartext_blocked")
        }

        val manifestResp = httpGet(manifestUrl, sessionToken, accept = "application/json", timeoutMs = 10_000)
            ?: return BundleSyncResult.Failed("manifest_network_error")
        when (manifestResp.code) {
            401 -> return BundleSyncResult.Unauthorized
            404 -> return BundleSyncResult.UnsupportedServer
            200 -> Unit
            else -> return BundleSyncResult.Failed("http_${manifestResp.code}")
        }

        val manifest = parseManifest(String(manifestResp.body, Charsets.UTF_8))
            ?: return BundleSyncResult.Failed("invalid_manifest")
        if (!isSafeVersion(manifest.bundleVersion)) {
            return BundleSyncResult.Failed("invalid_bundle_version")
        }

        val (curActive, curPending, curCSRF, afterCheck) = synchronized(lock) {
            meta.lastCheckedAtMs = System.currentTimeMillis()
            Quad(meta.activeVersion, meta.pendingVersion, meta.csrfToken, copyMeta(meta))
        }
        saveMeta(afterCheck)

        // 当前版本一致：补齐缺失 CSS 并按需原地修补 CSRF token（0 次 main.js 重下）
        if (curActive == manifest.bundleVersion && indexHtmlFile(manifest.bundleVersion).isFile) {
            backfillMissingStylesheets(manifest.bundleVersion, upstreamOrigin, sessionToken)
            if (manifest.csrfToken.isNotEmpty() && manifest.csrfToken != curCSRF) {
                if (patchCSRFToken(manifest.bundleVersion, manifest.csrfToken)) {
                    val updated = synchronized(lock) {
                        meta.csrfToken = manifest.csrfToken
                        htmlCacheVersion = null
                        htmlCacheData = null
                        copyMeta(meta)
                    }
                    saveMeta(updated)
                    return BundleSyncResult.CsrfUpdated
                }
            }
            return BundleSyncResult.UpToDate
        }

        // 待启用 B 槽已下载完整
        if (curPending == manifest.bundleVersion && indexHtmlFile(manifest.bundleVersion).isFile) {
            return BundleSyncResult.UpdateReady(manifest.bundleVersion)
        }

        val stagingDir = File(slotsDir, "${manifest.bundleVersion}.tmp")
        val finalDir = slotDir(manifest.bundleVersion)
        val stagingFilesDir = File(stagingDir, "files")
        runCatching { stagingDir.deleteRecursively() }
        if (!stagingFilesDir.mkdirs()) {
            return BundleSyncResult.Failed("mkdir_failed")
        }

        val paths = (if (manifest.preloadPaths.isEmpty()) listOf("/", manifest.mainJsPath) else manifest.preloadPaths).toMutableList()
        val seenPaths = paths.toMutableSet()
        var gotHTML = false
        var gotMainJS = false
        var idx = 0

        while (idx < paths.size) {
            val path = paths[idx++]
            if (!path.startsWith("/") || path.startsWith("//")) continue
            val isMain = path == manifest.mainJsPath || path.startsWith("/main.js")
            val timeoutMs = if (isMain) 90_000 else 20_000
            val resp = httpGet(
                url = upstreamOrigin + path,
                sessionToken = sessionToken,
                accept = if (path == "/") "text/html" else "*/*",
                timeoutMs = timeoutMs,
            )
            if (resp == null) {
                if (path == "/" || path == manifest.mainJsPath) {
                    runCatching { stagingDir.deleteRecursively() }
                    return BundleSyncResult.Failed("asset_download_failed")
                }
                continue
            }
            if (resp.code == 401) {
                runCatching { stagingDir.deleteRecursively() }
                return BundleSyncResult.Unauthorized
            }
            if (resp.code != 200) {
                if (path == "/" || path == manifest.mainJsPath) {
                    runCatching { stagingDir.deleteRecursively() }
                    return BundleSyncResult.Failed("asset_http_${resp.code}")
                }
                continue
            }

            val contentType = resp.contentType.ifEmpty { guessContentType(path) }
            if (path == "/") {
                val htmlStr = String(resp.body, Charsets.UTF_8)
                if (!contentType.lowercase().contains("text/html") || !htmlStr.contains("__APP_CONFIG__")) {
                    runCatching { stagingDir.deleteRecursively() }
                    return BundleSyncResult.Failed("invalid_html")
                }
                if (!writeFileAtomic(File(stagingDir, "index.html"), resp.body)) {
                    runCatching { stagingDir.deleteRecursively() }
                    return BundleSyncResult.Failed("write_html_failed")
                }
                gotHTML = true
                // 动态解析并预下载 HTML 引用的所有同源 CSS，杜绝弱网/冷启动裸 HTML
                for (cssPath in extractStylesheetPaths(htmlStr)) {
                    if (seenPaths.add(cssPath)) paths.add(cssPath)
                }
            } else {
                if (isMain) {
                    if (contentType.lowercase().contains("text/html") || resp.body.size <= 256) {
                        runCatching { stagingDir.deleteRecursively() }
                        return BundleSyncResult.Failed("invalid_main_js")
                    }
                    gotMainJS = true
                } else if (contentType.lowercase().contains("text/html") ||
                    resp.body.isEmpty() ||
                    resp.body.size > MAX_WRITE_THROUGH_BYTES
                ) {
                    continue
                }
                writeAssetToDir(stagingFilesDir, path, resp.body, contentType)
            }
        }

        if (!gotHTML || !gotMainJS) {
            runCatching { stagingDir.deleteRecursively() }
            return BundleSyncResult.Failed("incomplete_bundle")
        }

        runCatching { finalDir.deleteRecursively() }
        if (!stagingDir.renameTo(finalDir)) {
            runCatching { stagingDir.deleteRecursively() }
            return BundleSyncResult.Failed("promote_move_failed")
        }

        val (isFirstInstall, updatedMeta, keep) = synchronized(lock) {
            if (meta.activeVersion == null) {
                meta.activeVersion = manifest.bundleVersion
                meta.pendingVersion = null
                meta.csrfToken = manifest.csrfToken
                htmlCacheVersion = null
                htmlCacheData = null
                Triple(true, copyMeta(meta), setOf(manifest.bundleVersion))
            } else {
                meta.pendingVersion = manifest.bundleVersion
                val k = setOfNotNull(meta.activeVersion, manifest.bundleVersion)
                Triple(false, copyMeta(meta), k)
            }
        }
        saveMeta(updatedMeta)
        pruneObsoleteSlots(keep)
        return if (isFirstInstall) {
            BundleSyncResult.InstalledFirstTime(manifest.bundleVersion)
        } else {
            BundleSyncResult.UpdateReady(manifest.bundleVersion)
        }
    }

    private fun backfillMissingStylesheets(version: String, upstreamOrigin: String, sessionToken: String?) {
        val htmlStr = runCatching { indexHtmlFile(version).readText(Charsets.UTF_8) }.getOrNull() ?: return
        val dir = filesDir(version)
        for (cssPath in extractStylesheetPaths(htmlStr)) {
            val hash = sha256Hex(assetCacheKey(cssPath))
            if (File(dir, "$hash.body").isFile) continue
            val resp = httpGet(
                url = upstreamOrigin + cssPath,
                sessionToken = sessionToken,
                accept = "text/css,*/*;q=0.1",
                timeoutMs = 20_000,
            ) ?: continue
            if (resp.code != 200 || resp.body.isEmpty() || resp.body.size > MAX_WRITE_THROUGH_BYTES) continue
            val ct = resp.contentType.ifEmpty { guessContentType(cssPath) }
            if (ct.lowercase().contains("text/html")) continue
            writeAsset(version, cssPath, resp.body, ct)
        }
    }

    // ---- 内部辅助 ----

    private data class Quad<A, B, C, D>(val a: A, val b: B, val c: C, val d: D)
    private data class HttpResp(val code: Int, val contentType: String, val body: ByteArray)

    private fun httpGet(url: String, sessionToken: String?, accept: String, timeoutMs: Int): HttpResp? {
        if (!ServerConfig.isCleartextAllowed(url)) return null
        var conn: HttpURLConnection? = null
        return try {
            conn = (URL(url).openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = timeoutMs
                readTimeout = timeoutMs
                useCaches = false
                instanceFollowRedirects = false
                setRequestProperty("Accept", accept)
                setRequestProperty("Accept-Encoding", "gzip")
                if (!sessionToken.isNullOrEmpty()) {
                    setRequestProperty("Cookie", "agy_session=$sessionToken")
                }
            }
            val code = conn.responseCode
            val contentType = conn.getHeaderField("Content-Type").orEmpty()
            val encoding = conn.getHeaderField("Content-Encoding")?.lowercase().orEmpty()
            val rawStream: InputStream? = if (code >= 400) conn.errorStream else conn.inputStream
            val body = rawStream?.use { s ->
                val decoded = if (encoding.contains("gzip")) GZIPInputStream(s) else s
                decoded.readAllBytesLimited(MAX_WRITE_THROUGH_BYTES + 1)
            } ?: ByteArray(0)
            HttpResp(code, contentType, body)
        } catch (_: Throwable) {
            null
        } finally {
            runCatching { conn?.disconnect() }
        }
    }

    private fun InputStream.readAllBytesLimited(limit: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val buf = ByteArray(16 * 1024)
        while (out.size() < limit) {
            val n = read(buf, 0, minOf(buf.size, limit - out.size()))
            if (n < 0) break
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }

    private fun ensureDirectories() {
        slotsDir.mkdirs()
    }

    private fun slotDir(version: String) = File(slotsDir, version)
    private fun indexHtmlFile(version: String) = File(slotDir(version), "index.html")
    private fun filesDir(version: String) = File(slotDir(version), "files")

    private fun loadMetaAndAutoPromote() {
        if (metaFile.isFile) {
            runCatching {
                val o = JSONObject(metaFile.readText(Charsets.UTF_8))
                meta = OfflineBundleMeta(
                    activeVersion = o.optString("activeVersion").takeIf { it.isNotEmpty() },
                    pendingVersion = o.optString("pendingVersion").takeIf { it.isNotEmpty() },
                    csrfToken = o.optString("csrfToken").takeIf { it.isNotEmpty() },
                    lastCheckedAtMs = if (o.has("lastCheckedAtMs") && !o.isNull("lastCheckedAtMs")) o.optLong("lastCheckedAtMs") else null,
                )
            }
        }
        var dirty = false
        val pending = meta.pendingVersion
        if (pending != null && isSafeVersion(pending) && indexHtmlFile(pending).isFile) {
            meta.activeVersion = pending
            meta.pendingVersion = null
            dirty = true
        }
        val active = meta.activeVersion
        if (active != null && (!isSafeVersion(active) || !indexHtmlFile(active).isFile)) {
            meta.activeVersion = null
            dirty = true
        }
        if (dirty) saveMeta(copyMeta(meta))
        pruneObsoleteSlots(setOfNotNull(meta.activeVersion, meta.pendingVersion))
    }

    private fun saveMeta(snapshot: OfflineBundleMeta) {
        val obj = JSONObject().apply {
            snapshot.activeVersion?.let { put("activeVersion", it) }
            snapshot.pendingVersion?.let { put("pendingVersion", it) }
            snapshot.csrfToken?.let { put("csrfToken", it) }
            snapshot.lastCheckedAtMs?.let { put("lastCheckedAtMs", it) }
        }
        writeFileAtomic(metaFile, obj.toString().toByteArray(Charsets.UTF_8))
    }

    private fun writeAsset(version: String, pathAndQuery: String, body: ByteArray, contentType: String) {
        val dir = filesDir(version)
        dir.mkdirs()
        writeAssetToDir(dir, pathAndQuery, body, contentType)
    }

    private fun writeAssetToDir(dir: File, pathAndQuery: String, body: ByteArray, contentType: String) {
        val hash = sha256Hex(assetCacheKey(pathAndQuery))
        writeFileAtomic(File(dir, "$hash.body"), body)
        val metaJson = JSONObject().put("contentType", contentType).toString()
        writeFileAtomic(File(dir, "$hash.meta"), metaJson.toByteArray(Charsets.UTF_8))
    }

    private fun writeFileAtomic(target: File, data: ByteArray): Boolean {
        target.parentFile?.mkdirs()
        val tmp = File(target.parentFile, ".${target.name}.${System.nanoTime()}.tmp")
        return try {
            FileOutputStream(tmp).use { it.write(data) }
            if (tmp.renameTo(target)) {
                true
            } else {
                target.delete()
                tmp.renameTo(target)
            }
        } catch (_: Throwable) {
            false
        } finally {
            if (tmp.exists()) runCatching { tmp.delete() }
        }
    }

    private fun patchCSRFToken(version: String, token: String): Boolean {
        val file = indexHtmlFile(version)
        val html = runCatching { file.readText(Charsets.UTF_8) }.getOrNull() ?: return false
        if (!html.contains("__APP_CONFIG__")) return false
        val match = CSRF_FIELD_REGEX.find(html) ?: return false
        val quoted = JSONObject.quote(token)
        val updated = html.replaceRange(match.range, "\"csrfToken\":$quoted")
        return writeFileAtomic(file, updated.toByteArray(Charsets.UTF_8))
    }

    private fun pruneObsoleteSlots(keeping: Set<String>) {
        slotsDir.listFiles()?.forEach { f ->
            if (f.name !in keeping) {
                runCatching { f.deleteRecursively() }
            }
        }
    }

    private fun copyMeta(m: OfflineBundleMeta) = OfflineBundleMeta(
        activeVersion = m.activeVersion,
        pendingVersion = m.pendingVersion,
        csrfToken = m.csrfToken,
        lastCheckedAtMs = m.lastCheckedAtMs,
    )

    companion object {
        const val MAX_WRITE_THROUGH_BYTES = 32 * 1024 * 1024

        private val SAFE_VERSION_REGEX = Regex("^[A-Za-z0-9._-]+$")
        private val CSRF_FIELD_REGEX = Regex(""""csrfToken"\s*:\s*"(?:\\.|[^"\\])*"""")
        private val LINK_TAG_REGEX = Regex("""<link\b[^>]*>""", RegexOption.IGNORE_CASE)
        private val REL_ATTR_REGEX = Regex("""\brel\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+))""", RegexOption.IGNORE_CASE)
        private val HREF_ATTR_REGEX = Regex("""\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+))""", RegexOption.IGNORE_CASE)

        private val EXACT_CACHEABLE_PATHS = setOf(
            "/main.js",
            "/__agy/powertools/client.js",
            "/__agy/powertools/i18n.js",
            "/__agy/powertools/zh-tw.js",
            "/__agy/api/powertools/locale",
            "/__agy/push/client.js",
            "/__agy/custom-plugins/loader.js",
        )

        private val CACHEABLE_EXTENSIONS = setOf(
            "js", "mjs", "css",
            "woff2", "woff", "ttf", "otf",
            "svg", "png", "jpg", "jpeg", "webp", "ico",
            "wasm", "mp3", "webmanifest",
        )

        fun isSafeVersion(version: String): Boolean =
            version.isNotEmpty() && version.length <= 64 && !version.contains("..") && SAFE_VERSION_REGEX.matches(version)

        /** 同一 bundleVersion 在独立槽位目录中隔离，对 /main.js 去掉 query 参数以防重复缓存两份 15MB。 */
        fun assetCacheKey(pathAndQuery: String): String {
            val pathOnly = pathAndQuery.substringBefore('?')
            return if (pathOnly == "/main.js") "/main.js" else pathAndQuery
        }

        fun extractStylesheetPaths(html: String): List<String> {
            val seen = HashSet<String>()
            val result = mutableListOf<String>()
            for (match in LINK_TAG_REGEX.findAll(html)) {
                val tag = match.value
                val relMatch = REL_ATTR_REGEX.find(tag) ?: continue
                val hrefMatch = HREF_ATTR_REGEX.find(tag) ?: continue
                val relVal = firstNonEmptyGroup(relMatch).lowercase()
                val tokens = relVal.split(Regex("\\s+")).filter { it.isNotEmpty() }
                if ("stylesheet" !in tokens) continue
                val href = firstNonEmptyGroup(hrefMatch).trim()
                if (!href.startsWith("/") || href.startsWith("//") || href.startsWith("/__agy/api/")) continue
                if (seen.add(href)) result.add(href)
            }
            return result
        }

        private fun firstNonEmptyGroup(match: MatchResult): String {
            for (i in 1 until match.groupValues.size) {
                val v = match.groupValues[i]
                if (v.isNotEmpty()) return v
            }
            return ""
        }

        fun parseManifest(json: String): MobileManifest? {
            return try {
                val o = JSONObject(json)
                val arr: JSONArray? = o.optJSONArray("preloadPaths")
                val preload = if (arr == null) emptyList() else List(arr.length()) { arr.optString(it) }.filter { it.isNotEmpty() }
                val version = o.optString("bundleVersion", "")
                val mainPath = o.optString("mainJsPath", "/main.js")
                if (version.isEmpty() || mainPath.isEmpty()) return null
                MobileManifest(
                    schemaVersion = o.optInt("schemaVersion", 1),
                    bundleVersion = version,
                    cacheKey = o.optString("cacheKey", ""),
                    mainJsPath = mainPath,
                    mainJsEtag = o.optString("mainJsEtag", ""),
                    htmlHash = o.optString("htmlHash", ""),
                    csrfToken = o.optString("csrfToken", ""),
                    preloadPaths = preload,
                )
            } catch (_: Throwable) {
                null
            }
        }

        fun sha256Hex(input: String): String {
            val digest = MessageDigest.getInstance("SHA-256").digest(input.toByteArray(Charsets.UTF_8))
            val sb = StringBuilder(digest.size * 2)
            for (b in digest) {
                val v = b.toInt() and 0xFF
                sb.append("0123456789abcdef"[v ushr 4])
                sb.append("0123456789abcdef"[v and 0x0F])
            }
            return sb.toString()
        }

        fun guessContentType(pathAndQuery: String): String {
            val pathOnly = pathAndQuery.substringBefore('?')
            val dot = pathOnly.lastIndexOf('.')
            val ext = if (dot > pathOnly.lastIndexOf('/')) pathOnly.substring(dot + 1).lowercase() else ""
            return when (ext) {
                "js", "mjs" -> "application/javascript; charset=utf-8"
                "css" -> "text/css; charset=utf-8"
                "html" -> "text/html; charset=utf-8"
                "svg" -> "image/svg+xml"
                "png" -> "image/png"
                "jpg", "jpeg" -> "image/jpeg"
                "webp" -> "image/webp"
                "ico" -> "image/x-icon"
                "woff2" -> "font/woff2"
                "woff" -> "font/woff"
                "ttf" -> "font/ttf"
                "otf" -> "font/otf"
                "wasm" -> "application/wasm"
                "mp3" -> "audio/mpeg"
                "webmanifest" -> "application/manifest+json"
                else -> "application/octet-stream"
            }
        }
    }
}
