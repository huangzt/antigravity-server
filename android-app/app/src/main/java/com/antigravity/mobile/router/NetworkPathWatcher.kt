package com.antigravity.mobile.router

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Handler
import android.os.Looper

/**
 * 监听系统网络切换（Wi-Fi ↔ 蜂窝、断网 ↔ 恢复、VPN/接口变化），对照 iOS NetworkPathWatcher.swift。
 * 跳过注册时的首次回调，对连续抖动做 350ms 去抖，并实时暴露 cellularOnly 供 5G 冷启动跳过局域网探测。
 */
class NetworkPathWatcher(context: Context) {
    @Volatile var onPathChanged: ((Boolean) -> Unit)? = null

    private val cm = context.applicationContext.getSystemService(ConnectivityManager::class.java)
    private val mainHandler = Handler(Looper.getMainLooper())
    private val lock = Any()

    @Volatile private var _cellularOnly = false
    private var started = false
    private var hasInitialFingerprint = false
    private var lastFingerprint = ""
    private var debounceRunnable: Runnable? = null

    val cellularOnly: Boolean
        get() = _cellularOnly

    private val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) = refreshFromActiveNetwork()
        override fun onLost(network: Network) = refreshFromActiveNetwork()
        override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) = refreshFromActiveNetwork()
    }

    fun start() {
        synchronized(lock) {
            if (started || cm == null) return
            started = true
        }
        try {
            val req = NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .build()
            cm?.registerNetworkCallback(req, callback)
            // 先同步一次当前蜂窝状态，但保持 hasInitialFingerprint=false 避免冷启动误触发 onPathChanged
            updateCellularOnlyOnly()
        } catch (_: Throwable) {
            synchronized(lock) { started = false }
        }
    }

    fun stop() {
        synchronized(lock) {
            if (!started) return
            started = false
            debounceRunnable?.let(mainHandler::removeCallbacks)
            debounceRunnable = null
            hasInitialFingerprint = false
            lastFingerprint = ""
        }
        try {
            cm?.unregisterNetworkCallback(callback)
        } catch (_: Throwable) {
            // ignore
        }
    }

    private fun updateCellularOnlyOnly() {
        val manager = cm ?: return
        val active = manager.activeNetwork
        val caps = active?.let { manager.getNetworkCapabilities(it) }
        val satisfied = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true
        val wifi = caps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true
        val cell = caps?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true
        val eth = caps?.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) == true
        val vpn = caps?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
        _cellularOnly = satisfied && cell && !wifi && !eth && !vpn
    }

    private fun refreshFromActiveNetwork() {
        val manager = cm ?: return
        val active = manager.activeNetwork
        val caps = active?.let { manager.getNetworkCapabilities(it) }
        val satisfied = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true
        val wifi = caps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true
        val cell = caps?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true
        val eth = caps?.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) == true
        val vpn = caps?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
        _cellularOnly = satisfied && cell && !wifi && !eth && !vpn

        val fingerprint = "$satisfied|net:${active?.toString().orEmpty()}|wifi:$wifi|cell:$cell|eth:$eth|vpn:$vpn"
        val shouldEmit: Boolean
        synchronized(lock) {
            if (!hasInitialFingerprint) {
                hasInitialFingerprint = true
                lastFingerprint = fingerprint
                return
            }
            if (fingerprint == lastFingerprint) return
            lastFingerprint = fingerprint
            debounceRunnable?.let(mainHandler::removeCallbacks)
            val task = Runnable { onPathChanged?.invoke(satisfied) }
            debounceRunnable = task
            shouldEmit = true
            mainHandler.postDelayed(task, DEBOUNCE_MS)
        }
        if (!shouldEmit) return
    }

    companion object {
        private const val DEBOUNCE_MS = 350L
    }
}
