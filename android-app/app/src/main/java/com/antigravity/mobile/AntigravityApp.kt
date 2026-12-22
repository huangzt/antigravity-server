package com.antigravity.mobile

import android.app.Application
import com.antigravity.mobile.offline.SessionCookieStore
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
        SessionCookieStore.init(this)
        appViewModel = AppViewModel(this)
        PushManager.init(this)
        AgentStatusNotifier.ensureChannels(this)
        // 对照 iOS LiveActivityManager.startObserving：前后台切换时同步活跃任务、刷新通知权限
        AgentStatusNotifier.startObserving(this)
        // iOS 在这里设置 URLCache（64MB/256MB）。Android WebView 的 HTTP 磁盘缓存由系统管理、按 ETag/Cache-Control
        // 复用，没有设置容量的接口；缓存模式保持 WebSettings 默认的 LOAD_DEFAULT 即可（由 WebShell 负责）。
    }

    companion object {
        lateinit var instance: AntigravityApp
            private set
    }
}
