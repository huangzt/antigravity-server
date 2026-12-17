package com.antigravity.mobile.ui

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContract
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.updatePadding
import com.antigravity.mobile.R
import com.google.zxing.BarcodeFormat
import com.journeyapps.barcodescanner.BarcodeCallback
import com.journeyapps.barcodescanner.BarcodeResult
import com.journeyapps.barcodescanner.DecoratedBarcodeView
import com.journeyapps.barcodescanner.DefaultDecoderFactory

/**
 * 扫码页，对照 iOS QRScannerSheet.swift。返回扫到的原始文本（由 AppViewModel.handleScannedQR 解析）。
 * 使用 zxing-android-embedded 的 DecoratedBarcodeView（纯 View，不依赖 AppCompat），支持手电筒与相机权限引导。
 */
class QrScanActivity : ComponentActivity() {

    private lateinit var rootFrame: FrameLayout
    private lateinit var permissionOverlay: LinearLayout
    private lateinit var permissionTitle: TextView
    private lateinit var permissionDesc: TextView
    private lateinit var openSettingsBtn: Button
    private lateinit var topBar: LinearLayout
    private lateinit var torchBtn: Button
    private lateinit var hintBanner: TextView

    private var barcodeView: DecoratedBarcodeView? = null
    private var torchEnabled = false
    private var handledResult = false
    private var cameraPermissionRequested = false

    private val requestCameraPermission = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        if (granted) {
            startScanner()
        } else {
            showPermissionDenied()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        setResult(Activity.RESULT_CANCELED)

        buildViews()
        setContentView(rootFrame)

        if (!packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY)) {
            showNoCameraHardware()
            return
        }

        if (hasCameraPermission()) {
            startScanner()
        } else {
            cameraPermissionRequested = true
            requestCameraPermission.launch(Manifest.permission.CAMERA)
        }
    }

    override fun onResume() {
        super.onResume()
        if (!packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY)) return
        if (hasCameraPermission()) {
            if (barcodeView == null) {
                startScanner()
            } else {
                barcodeView?.resume()
            }
        } else if (cameraPermissionRequested) {
            showPermissionDenied()
        }
    }

    override fun onPause() {
        barcodeView?.pause()
        super.onPause()
    }

    override fun onDestroy() {
        barcodeView?.pause()
        super.onDestroy()
    }

    private fun hasCameraPermission(): Boolean =
        ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED

    private fun buildViews() {
        rootFrame = FrameLayout(this).apply {
            setBackgroundColor(Color.BLACK)
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
        }

        // 顶部悬浮栏（关闭 + 手电筒）
        topBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.TOP,
            )

            addView(overlayPillButton("取消") { finish() })

            addView(TextView(context).apply {
                text = "扫描服务器二维码"
                textSize = 16f
                setTypeface(typeface, Typeface.BOLD)
                setTextColor(Color.WHITE)
                gravity = Gravity.CENTER
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
            })

            torchBtn = overlayPillButton("手电筒") {
                toggleTorch()
            }.apply {
                visibility = if (packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_FLASH)) {
                    View.VISIBLE
                } else {
                    View.INVISIBLE
                }
            }
            addView(torchBtn)
        }
        rootFrame.addView(topBar)

        // 底部扫描引导
        hintBanner = TextView(this).apply {
            text = "对准电脑端 Antigravity 页面上的二维码，扫码后将自动保存地址并完成登录"
            textSize = 13f
            setTextColor(Color.WHITE)
            gravity = Gravity.CENTER
            background = GradientDrawable().apply {
                shape = GradientDrawable.RECTANGLE
                cornerRadius = dp(12).toFloat()
                setColor(0xAA000000.toInt())
            }
            setPadding(dp(16), dp(12), dp(16), dp(12))
            layoutParams = FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.WRAP_CONTENT,
                Gravity.BOTTOM,
            ).apply {
                marginStart = dp(20)
                marginEnd = dp(20)
                bottomMargin = dp(28)
            }
        }
        rootFrame.addView(hintBanner)

        // 相机权限被拒 / 无硬件时的引导页
        permissionOverlay = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setBackgroundColor(colorRes(R.color.agy_background))
            visibility = View.GONE
            layoutParams = FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT,
            )

            permissionTitle = TextView(context).apply {
                text = "未开启相机权限"
                textSize = 20f
                setTypeface(typeface, Typeface.BOLD)
                setTextColor(colorRes(R.color.agy_text_primary))
                gravity = Gravity.CENTER
            }
            addView(permissionTitle)

            permissionDesc = TextView(context).apply {
                text = "请在系统「设置 → 应用 → Antigravity → 权限」中允许使用相机，以便扫码自动配置。"
                textSize = 14f
                setTextColor(colorRes(R.color.agy_text_secondary))
                gravity = Gravity.CENTER
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply {
                    topMargin = dp(10)
                    bottomMargin = dp(22)
                }
            }
            addView(permissionDesc)

            openSettingsBtn = primaryButton("前往系统设置") {
                openAppDetailsSettings()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { bottomMargin = dp(12) }
                minWidth = dp(160)
            }
            addView(openSettingsBtn)

            addView(secondaryButton("取消") { finish() }.apply {
                minWidth = dp(160)
            })
        }
        rootFrame.addView(permissionOverlay)

        ViewCompat.setOnApplyWindowInsetsListener(rootFrame) { _, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            topBar.updatePadding(bars.left + dp(14), bars.top + dp(12), bars.right + dp(14), dp(12))
            (hintBanner.layoutParams as FrameLayout.LayoutParams).bottomMargin = bars.bottom + dp(24)
            hintBanner.requestLayout()
            permissionOverlay.updatePadding(bars.left + dp(24), bars.top + dp(24), bars.right + dp(24), bars.bottom + dp(24))
            insets
        }
        ViewCompat.requestApplyInsets(rootFrame)
    }

    private fun overlayPillButton(label: String, onClick: () -> Unit): Button = Button(this).apply {
        text = label
        isAllCaps = false
        textSize = 14f
        setTextColor(Color.WHITE)
        background = GradientDrawable().apply {
            shape = GradientDrawable.RECTANGLE
            cornerRadius = dp(999).toFloat()
            setColor(0x88000000.toInt())
        }
        setPadding(dp(14), dp(6), dp(14), dp(6))
        minHeight = dp(36)
        minWidth = dp(64)
        stateListAnimator = null
        setOnClickListener { onClick() }
    }

    private fun startScanner() {
        permissionOverlay.visibility = View.GONE
        topBar.visibility = View.VISIBLE
        hintBanner.visibility = View.VISIBLE

        if (barcodeView == null) {
            val view = DecoratedBarcodeView(this).apply {
                layoutParams = FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.MATCH_PARENT,
                    FrameLayout.LayoutParams.MATCH_PARENT,
                )
                statusView?.visibility = View.GONE
                barcodeView.decoderFactory = DefaultDecoderFactory(listOf(BarcodeFormat.QR_CODE))
                decodeSingle(object : BarcodeCallback {
                    override fun barcodeResult(result: BarcodeResult?) {
                        val text = result?.text?.trim().orEmpty()
                        if (text.isEmpty() || handledResult) return
                        handledResult = true
                        rootFrame.performConfirmHaptic()
                        finishWithResult(text)
                    }
                })
            }
            barcodeView = view
            rootFrame.addView(view, 0)
        }
        barcodeView?.resume()
    }

    private fun toggleTorch() {
        val view = barcodeView ?: return
        torchEnabled = !torchEnabled
        if (torchEnabled) {
            view.setTorchOn()
            torchBtn.text = "关手电筒"
        } else {
            view.setTorchOff()
            torchBtn.text = "手电筒"
        }
    }

    private fun showPermissionDenied() {
        permissionTitle.text = "未开启相机权限"
        permissionDesc.text = "请在系统「设置 → 应用 → Antigravity → 权限」中允许使用相机，以便扫码自动配置。"
        openSettingsBtn.visibility = View.VISIBLE
        permissionOverlay.visibility = View.VISIBLE
        topBar.visibility = View.GONE
        hintBanner.visibility = View.GONE
    }

    private fun showNoCameraHardware() {
        permissionTitle.text = "无法使用相机扫码"
        permissionDesc.text = "当前设备不支持相机扫码，请返回手动输入服务器地址。"
        openSettingsBtn.visibility = View.GONE
        permissionOverlay.visibility = View.VISIBLE
        topBar.visibility = View.GONE
        hintBanner.visibility = View.GONE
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
