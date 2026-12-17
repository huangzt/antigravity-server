package com.antigravity.mobile.ui

import android.content.Context
import android.content.Intent
import android.graphics.Typeface
import android.os.Bundle
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.enableEdgeToEdge
import com.antigravity.mobile.AntigravityApp
import com.antigravity.mobile.R

/**
 * 首次引导：扫码自动配置或手动填入公网/局域网地址。对照 iOS OnboardingView.swift。
 */
class OnboardingActivity : ComponentActivity() {

    private val vm get() = AntigravityApp.instance.appViewModel

    private lateinit var errorText: TextView

    private val scanQr = registerForActivityResult(QrScanActivity.Contract()) { raw ->
        if (raw == null) return@registerForActivityResult
        val err = vm.handleScannedQR(raw)
        if (err != null) {
            errorText.text = err
            errorText.visibility = View.VISIBLE
            Toast.makeText(this, err, Toast.LENGTH_SHORT).show()
        }
        if (vm.config.hasAnyRoute) {
            finish()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)

        val publicInput = styledInput("例如：https://mac.example.com:8444").apply {
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
            imeOptions = EditorInfo.IME_ACTION_NEXT
            setText(vm.config.publicURL)
        }
        val lanInput = styledInput("例如：http://192.168.3.21:8765").apply {
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
            imeOptions = EditorInfo.IME_ACTION_DONE
            setText(vm.config.lanURLs.firstOrNull().orEmpty())
        }

        errorText = TextView(this).apply {
            textSize = 13f
            setTextColor(colorRes(R.color.agy_danger))
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = dp(10) }
        }

        val submitAction = {
            errorText.visibility = View.GONE
            vm.saveInitialSetup(publicInput.text.toString(), lanInput.text.toString())
            if (vm.config.hasAnyRoute) {
                finish()
            } else {
                errorText.text = "请至少填写一个有效的公网地址或局域网地址"
                errorText.visibility = View.VISIBLE
            }
        }
        lanInput.setOnEditorActionListener { _, actionId, _ ->
            if (actionId == EditorInfo.IME_ACTION_DONE) {
                submitAction()
                true
            } else {
                false
            }
        }

        val content = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            val p = dp(20)
            setPadding(p, dp(28), p, dp(28))

            addView(TextView(context).apply {
                text = "连接你的 Antigravity"
                textSize = 26f
                setTypeface(typeface, Typeface.BOLD)
                setTextColor(colorRes(R.color.agy_text_primary))
            })

            addView(TextView(context).apply {
                text = "填一次地址，以后在家或公司连 Wi-Fi 会自动走局域网直连，出门自动切回公网地址，全程免重复登录。"
                textSize = 14f
                setTextColor(colorRes(R.color.agy_text_secondary))
                setLineSpacing(dp(3).toFloat(), 1f)
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply {
                    topMargin = dp(8)
                    bottomMargin = dp(22)
                }
            })

            // 推荐入口：扫码
            addView(cardContainer().apply {
                addView(primaryButton("扫描电脑端二维码（推荐）") {
                    errorText.visibility = View.GONE
                    scanQr.launch(Unit)
                }.apply {
                    layoutParams = LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT,
                    )
                })
                addView(TextView(context).apply {
                    text = "对准电脑端页面上的二维码，自动填入地址并完成登录。"
                    textSize = 12f
                    setTextColor(colorRes(R.color.agy_text_secondary))
                    gravity = Gravity.CENTER
                    layoutParams = LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT,
                    ).apply { topMargin = dp(8) }
                })
            })

            // 分隔文字
            addView(TextView(context).apply {
                text = "或手动输入地址"
                textSize = 13f
                setTextColor(colorRes(R.color.agy_text_secondary))
                gravity = Gravity.CENTER
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply {
                    topMargin = dp(18)
                    bottomMargin = dp(12)
                }
            })

            // 手动输入表单
            addView(cardContainer().apply {
                addView(fieldLabel("公网访问地址"))
                addView(publicInput)

                addView(fieldLabel("局域网地址（选填，连接后也会自动同步）").apply {
                    (layoutParams as LinearLayout.LayoutParams).topMargin = dp(14)
                })
                addView(lanInput)

                addView(errorText)

                addView(secondaryButton("手动连接") { submitAction() }.apply {
                    layoutParams = LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT,
                    ).apply { topMargin = dp(16) }
                })
            })
        }

        val scroll = ScrollView(this).apply {
            setBackgroundColor(colorRes(R.color.agy_background))
            isFillViewport = true
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            addView(content)
            applySystemBarPadding()
        }
        setContentView(scroll)

        // 没配置就返回 = 退出 App，避免与 MainActivity 互相拉起
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (vm.config.hasAnyRoute) {
                    finish()
                } else {
                    finishAffinity()
                }
            }
        })
    }

    private fun fieldLabel(text: String): TextView = TextView(this).apply {
        this.text = text
        textSize = 13f
        setTypeface(typeface, Typeface.BOLD)
        setTextColor(colorRes(R.color.agy_text_primary))
        layoutParams = LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT,
            LinearLayout.LayoutParams.WRAP_CONTENT,
        ).apply { bottomMargin = dp(6) }
    }

    companion object {
        fun intent(context: Context) = Intent(context, OnboardingActivity::class.java)
    }
}
