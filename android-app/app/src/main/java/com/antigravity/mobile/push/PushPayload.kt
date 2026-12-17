package com.antigravity.mobile.push

/**
 * FCM data 消息解析（约定见看板 #4 与 docs/android-fcm-push.md）。所有值都是字符串。
 *
 * 纯 Kotlin、不依赖 Android，便于 JVM 单测。缺字段时尽量兼容：
 * - 没有 type：有 title/body 视为 alert；只有 status + 对话 id 视为 status；
 * - 没有 conversationId：尝试从 url 的 /c/<id> 里取；
 * - url 不安全或缺失：退回 /c/<id>，没有对话时为 "/"。
 */
sealed class PushPayload {
    abstract val conversationId: String
    abstract val url: String
    abstract val sentAtMs: Long?

    data class Alert(
        override val conversationId: String,
        override val url: String,
        override val sentAtMs: Long?,
        val title: String,
        val body: String,
        /** 同 tag 的新通知替换旧通知。 */
        val tag: String,
        /** interruptionLevel=time-sensitive（等待批准/出错）→ 高重要性渠道。 */
        val timeSensitive: Boolean,
        /** 可选：WAITING_APPROVAL | COMPLETED | FAILED。 */
        val status: AgentStatusNotifier.Status?,
    ) : PushPayload()

    data class StatusUpdate(
        override val conversationId: String,
        override val url: String,
        override val sentAtMs: Long?,
        val status: AgentStatusNotifier.AgentStatus,
    ) : PushPayload()

    companion object {
        const val TYPE_ALERT = "alert"
        const val TYPE_STATUS = "status"
        const val DEFAULT_ALERT_TITLE = "Antigravity"
        const val DEFAULT_ALERT_BODY = "有新的动态，轻点查看"
        const val DEFAULT_ALERT_TAG = "agy-alert"

        private val SAFE_ID = Regex("^[A-Za-z0-9._-]{1,128}$")

        fun parse(data: Map<String, String>?, nowMs: Long = System.currentTimeMillis()): PushPayload? {
            if (data.isNullOrEmpty()) return null
            val type = data["type"]?.trim()?.lowercase().orEmpty()
            val cid = data["conversationId"]?.trim().orEmpty()
                .ifEmpty { conversationIdFromPath(data["url"]).orEmpty() }
            val sentAt = parseEpochMs(data["sentAt"])
            val url = PushManager.sanitizeDeepLinkPath(data["url"]) ?: defaultPath(cid)
            return when (type) {
                TYPE_STATUS -> parseStatus(data, cid, url, sentAt, nowMs)
                TYPE_ALERT -> parseAlert(data, cid, url, sentAt, explicit = true)
                else -> when {
                    hasAlertContent(data) -> parseAlert(data, cid, url, sentAt, explicit = false)
                    type.isEmpty() && !data["status"].isNullOrBlank() -> parseStatus(data, cid, url, sentAt, nowMs)
                    else -> null
                }
            }
        }

        private fun hasAlertContent(data: Map<String, String>): Boolean =
            !data["title"].isNullOrBlank() || !data["body"].isNullOrBlank()

        private fun parseAlert(
            data: Map<String, String>,
            cid: String,
            url: String,
            sentAt: Long?,
            explicit: Boolean,
        ): Alert? {
            val rawTitle = data["title"]?.trim().orEmpty()
            val rawBody = data["body"]?.trim().orEmpty()
            if (!explicit && rawTitle.isEmpty() && rawBody.isEmpty()) return null
            val level = data["interruptionLevel"]?.trim()?.lowercase().orEmpty()
            return Alert(
                conversationId = cid,
                url = url,
                sentAtMs = sentAt,
                title = rawTitle.ifEmpty { DEFAULT_ALERT_TITLE },
                body = rawBody.ifEmpty { if (rawTitle.isEmpty()) DEFAULT_ALERT_BODY else "" },
                tag = data["tag"]?.trim().orEmpty().ifEmpty {
                    if (cid.isNotEmpty()) "cascade-$cid" else DEFAULT_ALERT_TAG
                },
                timeSensitive = level == "time-sensitive" || level == "critical",
                status = data["status"]?.trim()?.uppercase()?.let { raw ->
                    AgentStatusNotifier.Status.entries.firstOrNull { it.wire == raw }
                },
            )
        }

        private fun parseStatus(
            data: Map<String, String>,
            cid: String,
            url: String,
            sentAt: Long?,
            nowMs: Long,
        ): StatusUpdate? {
            if (cid.isEmpty()) return null
            val status = AgentStatusNotifier.AgentStatus(
                cascadeId = cid,
                conversationTitle = (data["conversationTitle"] ?: data["title"])?.trim().orEmpty(),
                status = AgentStatusNotifier.Status.fromWire(data["status"]?.trim()?.uppercase()),
                stepCount = parseNonNegativeInt(data["stepCount"]),
                latestAction = data["latestAction"]?.trim().orEmpty(),
                runningTaskCount = parseNonNegativeInt(data["runningTaskCount"]),
                activeTaskTitle = data["activeTaskTitle"]?.trim()?.takeIf { it.isNotEmpty() },
                activeTaskCommand = data["activeTaskCommand"]?.trim()?.takeIf { it.isNotEmpty() },
                hasPendingAction = parseBool(data["hasPendingAction"]),
                startedAtMs = parseEpochMs(data["startedAt"]),
                lastUpdatedMs = sentAt ?: nowMs,
            )
            return StatusUpdate(conversationId = cid, url = url, sentAtMs = sentAt, status = status)
        }

        /** "/c/<id>" 或 "/c/<id>/..." → id；其他返回 null。 */
        fun conversationIdFromPath(path: String?): String? {
            val p = path?.trim().orEmpty()
            if (!p.startsWith("/c/")) return null
            val id = p.removePrefix("/c/").takeWhile { it != '/' && it != '?' && it != '#' }
            return id.takeIf { SAFE_ID.matches(it) }
        }

        /** 对话 id 合法时为 /c/<id>，否则回到首页 "/"。 */
        fun defaultPath(conversationId: String?): String {
            val id = conversationId?.trim().orEmpty()
            return if (SAFE_ID.matches(id)) "/c/$id" else "/"
        }

        fun parseBool(raw: String?): Boolean = when (raw?.trim()?.lowercase()) {
            "true", "1", "yes" -> true
            else -> false
        }

        fun parseNonNegativeInt(raw: String?): Int {
            val s = raw?.trim().orEmpty()
            val n = s.toIntOrNull() ?: s.toDoubleOrNull()?.toInt() ?: 0
            return n.coerceAtLeast(0)
        }

        /** 时间戳：毫秒（>1e12）、秒（>1e9）或 iOS 参考日期（2001 起的秒）统一转成 epoch 毫秒。 */
        fun parseEpochMs(raw: String?): Long? = raw?.trim()?.toDoubleOrNull()?.let { flexibleEpochMs(it) }

        fun flexibleEpochMs(value: Double): Long? = when {
            value.isNaN() || value <= 0 -> null
            value > 1e12 -> value.toLong()
            value > 1e9 -> (value * 1000).toLong()
            else -> ((value + APPLE_REFERENCE_EPOCH_S) * 1000).toLong()
        }

        /** 2001-01-01T00:00:00Z 的 unix 秒（Swift Date 的 timeIntervalSinceReferenceDate 基准）。 */
        private const val APPLE_REFERENCE_EPOCH_S = 978_307_200.0
    }
}
