package com.antigravity.mobile.ui

import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.activity.enableEdgeToEdge
import com.antigravity.mobile.AntigravityApp

/**
 * 原生设置：线路测速/切换、公网与局域网地址管理、推送与状态通知开关、测试推送、扫码。
 * 对照 iOS NativeSettingsSheet.swift。空壳，TODO(ui)。
 */
class SettingsActivity : ComponentActivity() {

    private val vm get() = AntigravityApp.instance.appViewModel

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        val c = vm.config
        setContentView(verticalScreen("App 网络与推送设置").apply {
            addView(TextView(context).apply {
                text = "公网：${c.publicURL.ifEmpty { "未设置" }}\n局域网：${c.lanURLs.joinToString().ifEmpty { "无" }}\n当前：${c.lastActiveOrigin ?: "-"}"
            })
        })
    }

    companion object {
        fun intent(context: Context) = Intent(context, SettingsActivity::class.java)
    }
}
