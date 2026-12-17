package com.antigravity.mobile.ui

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContract
import android.widget.TextView

/**
 * 扫码页，对照 iOS QRScannerSheet.swift。返回扫到的原始文本（由 AppViewModel.handleScannedQR 解析）。
 * 空壳，TODO(ui)：用 zxing-android-embedded 的 DecoratedBarcodeView，申请 CAMERA 权限，支持手电筒。
 *
 * 调用方：registerForActivityResult(QrScanActivity.Contract()) { text: String? -> ... }
 */
class QrScanActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        setContentView(verticalScreen("扫码").apply {
            addView(TextView(context).apply { text = "TODO: 相机扫码" })
        })
        setResult(Activity.RESULT_CANCELED)
    }

    /** 扫码成功时调用：返回结果并关闭。 */
    fun finishWithResult(text: String) {
        setResult(Activity.RESULT_OK, Intent().putExtra(EXTRA_RESULT, text))
        finish()
    }

    class Contract : ActivityResultContract<Unit, String?>() {
        override fun createIntent(context: Context, input: Unit): Intent =
            Intent(context, QrScanActivity::class.java)

        override fun parseResult(resultCode: Int, intent: Intent?): String? =
            if (resultCode == Activity.RESULT_OK) intent?.getStringExtra(EXTRA_RESULT) else null
    }

    companion object {
        const val EXTRA_RESULT = "qr_text"
    }
}
