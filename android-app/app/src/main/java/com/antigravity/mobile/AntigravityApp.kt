package com.antigravity.mobile

import android.app.Application
import com.antigravity.mobile.push.AgentStatusNotifier
import com.antigravity.mobile.push.PushManager

/**
 * 应用入口，对照 iOS AntigravityMobileApp.swift + AppDelegate.didFinishLaunching。
 * 持有进程级唯一的 AppViewModel（对照 iOS ContentView 的 @StateObject），各 Activity 通过
 * AntigravityApp.instance.appViewModel 共享同一份状态。
 */
class AntigravityApp : Application() {
    lateinit var appViewModel: AppViewModel
        private set

    override fun onCreate() {
        super.onCreate()
        instance = this
        appViewModel = AppViewModel(this)
        PushManager.init(this)
        AgentStatusNotifier.ensureChannels(this)
        // TODO(push): AgentStatusNotifier.startObserving(this)；WebView 磁盘缓存策略（对照 iOS URLCache 64MB/256MB）
    }

    companion object {
        lateinit var instance: AntigravityApp
            private set
    }
}
