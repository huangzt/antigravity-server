package com.antigravity.mobile.push

import com.antigravity.mobile.push.AgentStatusNotifier.AgentStatus
import com.antigravity.mobile.push.AgentStatusNotifier.Status
import org.json.JSONObject

/**
 * 解析 GET /__agy/api/push/apns/live-activity/active 的响应：
 * {"ok":true,"activities":[{"cascadeId":"…","state":{ContentState}}]}
 * ContentState 字段与缺省值对照 ios-app/Shared/AgentActivityAttributes.swift 的 init(from:)；
 * 时间戳是 1970 起的秒（兼容 iOS 参考日期与毫秒）。
 */
object ActiveSnapshotParser {
    /** 响应无效或 ok != true 时返回 null（调用方换下一条线路）。 */
    fun parse(json: String?, nowMs: Long = System.currentTimeMillis()): List<AgentStatus>? {
        if (json.isNullOrBlank()) return null
        val root = try { JSONObject(json) } catch (_: Exception) { return null }
        if (!root.optBoolean("ok", false)) return null
        val arr = root.optJSONArray("activities") ?: return emptyList()
        val out = ArrayList<AgentStatus>(arr.length())
        for (i in 0 until arr.length()) {
            val item = arr.optJSONObject(i) ?: continue
            val cid = item.optString("cascadeId", "").trim()
            val st = item.optJSONObject("state") ?: continue
            if (cid.isEmpty()) continue
            out += AgentStatus(
                cascadeId = cid,
                conversationTitle = st.optString("conversationTitle", "").trim(),
                status = Status.fromWire(st.optString("status", "RUNNING").trim().uppercase()),
                stepCount = if (st.has("stepCount")) st.optInt("stepCount", 1).coerceAtLeast(0) else 1,
                latestAction = st.optString("latestAction", "").trim()
                    .ifEmpty { AgentStatusContent.DEFAULT_RUNNING_ACTION },
                runningTaskCount = st.optInt("runningTaskCount", 0).coerceAtLeast(0),
                activeTaskTitle = optNonEmpty(st, "activeTaskTitle"),
                activeTaskCommand = optNonEmpty(st, "activeTaskCommand"),
                hasPendingAction = st.optBoolean("hasPendingAction", false),
                startedAtMs = optEpochMs(st, "startedAt"),
                lastUpdatedMs = optEpochMs(st, "lastUpdated") ?: nowMs,
            )
        }
        return out
    }

    private fun optNonEmpty(o: JSONObject, key: String): String? =
        if (o.isNull(key)) null else o.optString(key, "").trim().takeIf { it.isNotEmpty() }

    private fun optEpochMs(o: JSONObject, key: String): Long? {
        if (!o.has(key) || o.isNull(key)) return null
        val d = o.optDouble(key, Double.NaN)
        if (!d.isNaN()) return PushPayload.flexibleEpochMs(d)
        return PushPayload.parseEpochMs(o.optString(key, ""))
    }
}
