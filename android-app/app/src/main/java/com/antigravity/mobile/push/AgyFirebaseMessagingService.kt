package com.antigravity.mobile.push

import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage

/** FCM 入口。只做转发，逻辑放在 PushManager / AgentStatusNotifier。服务端只发 data 消息（看板 #4）。 */
class AgyFirebaseMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        PushManager.onNewToken(token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val data = message.data
        // type=status → 常驻状态通知；其余（type=alert / 缺 type 但有标题正文）→ 提醒通知
        if (AgentStatusNotifier.onPushPayload(applicationContext, data)) return
        PushManager.showAlertFromPush(applicationContext, data)
    }
}
