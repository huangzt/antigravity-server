package com.antigravity.mobile.push

import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage

/** FCM 入口。只做转发，逻辑放在 PushManager / AgentStatusNotifier。 */
class AgyFirebaseMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        PushManager.onNewToken(token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        // TODO(push): 状态类消息交给 AgentStatusNotifier.onPushPayload，其余显示为提醒通知（带 EXTRA_DEEP_LINK）
        AgentStatusNotifier.onPushPayload(applicationContext, message.data)
    }
}
