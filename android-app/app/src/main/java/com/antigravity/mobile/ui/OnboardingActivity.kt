package com.antigravity.mobile.ui

import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.widget.Button
import android.widget.EditText
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.enableEdgeToEdge
import com.antigravity.mobile.AntigravityApp

/**
 * 首次引导：填公网域名 / 局域网地址或扫码。对照 iOS OnboardingView.swift。
 * 目前只有能跑通流程的最小表单；TODO(ui) 按 iOS 设计补全。
 */
class OnboardingActivity : ComponentActivity() {

    private val vm get() = AntigravityApp.instance.appViewModel

    private val scanQr = registerForActivityResult(QrScanActivity.Contract()) { raw ->
        if (raw == null) return@registerForActivityResult
        vm.handleScannedQR(raw)?.let { Toast.makeText(this, it, Toast.LENGTH_SHORT).show() }
        if (vm.config.hasAnyRoute) finish()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        val publicInput = EditText(this).apply { hint = "公网域名，如 agy.example.com" }
        val lanInput = EditText(this).apply { hint = "局域网地址（可选），如 192.168.1.8:8080" }
        setContentView(verticalScreen("连接 Antigravity").apply {
            addView(publicInput)
            addView(lanInput)
            addView(Button(context).apply {
                text = "扫码"
                setOnClickListener { scanQr.launch(Unit) }
            })
            addView(Button(context).apply {
                text = "继续"
                setOnClickListener {
                    vm.saveInitialSetup(publicInput.text.toString(), lanInput.text.toString())
                    if (vm.config.hasAnyRoute) finish()
                }
            })
        })
        // 没配置就返回 = 退出 App，避免与 MainActivity 互相拉起
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() = finishAffinity()
        })
    }

    companion object {
        fun intent(context: Context) = Intent(context, OnboardingActivity::class.java)
    }
}
