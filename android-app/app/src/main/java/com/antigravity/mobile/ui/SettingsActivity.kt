package com.antigravity.mobile.ui

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Typeface
import android.os.Bundle
import android.text.InputType
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.Switch
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.enableEdgeToEdge
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.antigravity.mobile.AntigravityApp
import com.antigravity.mobile.AppUiState
import com.antigravity.mobile.R
import com.antigravity.mobile.WebCommand
import com.antigravity.mobile.model.RouteKind
import com.antigravity.mobile.push.PushManager
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

/**
 * 原生设置页：线路测速与切换、公网/局域网地址管理、推送开关与测试、实时状态通知、扫码导入与刷新。
 * 对照 iOS NativeSettingsSheet.swift。
 */
class SettingsActivity : ComponentActivity() {

    private val vm get() = AntigravityApp.instance.appViewModel

    private lateinit var activeStatusTitle: TextView
    private lateinit var activeStatusSub: TextView
    private lateinit var recheckButton: Button
    private lateinit var preferLanSwitch: Switch
    private lateinit var routesContainer: LinearLayout
    private lateinit var publicUrlInput: EditText
    private lateinit var lanListContainer: LinearLayout
    private lateinit var lanUrlInput: EditText
    private lateinit var pushSwitch: Switch
    private lateinit var pushStatusText: TextView
    private lateinit var openNotifSettingsBtn: Button
    private lateinit var liveStatusSwitch: Switch
    private lateinit var offlineModeSwitch: Switch
    private lateinit var offlineModeHintText: TextView
    private lateinit var offlineCacheDetails: LinearLayout
    private lateinit var offlineVersionText: TextView
    private lateinit var offlineSizeText: TextView
    private lateinit var offlineCheckBtn: Button
    private lateinit var offlineApplyBtn: Button

    private var updatingSwitches = false
    private var lastLoadedPublicUrl: String? = null
    private var showUnreachableRoutes = false
    private lateinit var pruneUnreachableLanBtn: Button

    private val scanQr = registerForActivityResult(QrScanActivity.Contract()) { raw ->
        if (raw == null) return@registerForActivityResult
        val err = vm.handleScannedQR(raw)
        if (err != null) {
            Toast.makeText(this, err, Toast.LENGTH_SHORT).show()
        } else {
            Toast.makeText(this, "已导入二维码配置", Toast.LENGTH_SHORT).show()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)

        setContentView(buildLayout())

        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                launch {
                    combine(vm.state, PushManager.state) { ui, push -> ui to push }
                        .collect { (ui, push) -> render(ui, push) }
                }
                launch {
                    vm.state.map { it.toastMessage }.distinctUntilChanged().collect { msg ->
                        if (!msg.isNullOrBlank()) {
                            Toast.makeText(this@SettingsActivity, msg, Toast.LENGTH_SHORT).show()
                            vm.clearToast()
                        }
                    }
                }
            }
        }
    }

    override fun onResume() {
        super.onResume()
        PushManager.refreshPermissionStatus(this)
        vm.refreshOfflineCacheStats()
    }

    @Deprecated("Deprecated in Java")
    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<String>,
        grantResults: IntArray,
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == PushManager.REQUEST_CODE_POST_NOTIFICATIONS) {
            PushManager.refreshPermissionStatus(this)
            if (grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED && vm.config.pushEnabled) {
                vm.scope.launch { vm.registerPushIfPossible() }
            }
        }
    }

    private fun buildLayout(): View {
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(colorRes(R.color.agy_background))
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            applySystemBarPadding()
        }

        // 顶部栏
        val topBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(20), dp(14), dp(16), dp(10))
            addView(TextView(context).apply {
                text = "网络与推送设置"
                textSize = 20f
                setTypeface(typeface, Typeface.BOLD)
                setTextColor(colorRes(R.color.agy_text_primary))
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
            })
            addView(secondaryButton("完成") { finish() })
        }
        root.addView(topBar)

        val content = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(16), dp(4), dp(16), dp(28))
        }

        // 1. 当前连接
        content.addView(sectionHeader("当前连接"))
        content.addView(cardContainer().apply {
            activeStatusTitle = TextView(context).apply {
                textSize = 16f
                setTypeface(typeface, Typeface.BOLD)
                setTextColor(colorRes(R.color.agy_text_primary))
            }
            activeStatusSub = TextView(context).apply {
                textSize = 13f
                setTextColor(colorRes(R.color.agy_text_secondary))
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(4) }
            }
            addView(activeStatusTitle)
            addView(activeStatusSub)

            val btnRow = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(12) }
            }
            recheckButton = primaryButton("重新测速") {
                vm.scope.launch {
                    vm.evaluateAndConnect(forceSwitch = true, showToastOnSwitch = true)
                }
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginEnd = dp(8)
                }
            }
            btnRow.addView(recheckButton)
            btnRow.addView(secondaryButton("扫码导入") {
                scanQr.launch(Unit)
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
            })
            addView(btnRow)

            addView(dividerView())

            val (prefRow, sw) = switchRow("在家/公司优先使用局域网直连", vm.config.preferLAN) { checked ->
                if (!updatingSwitches) vm.setPreferLAN(checked)
            }
            preferLanSwitch = sw
            addView(prefRow)
        })

        // 2. 可用线路（点击立即切换）
        content.addView(sectionHeader("可用线路（点击立即切换）"))
        routesContainer = cardContainer()
        content.addView(routesContainer)

        // 3. 公网访问地址
        content.addView(sectionHeader("公网访问地址"))
        content.addView(cardContainer().apply {
            publicUrlInput = styledInput("例如：https://mac.example.com:8444").apply {
                inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
                imeOptions = EditorInfo.IME_ACTION_DONE
            }
            val row = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                addView(publicUrlInput.apply {
                    layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginEnd = dp(8)
                    }
                })
                addView(primaryButton("保存") {
                    val raw = publicUrlInput.text.toString().trim()
                    vm.updatePublicURL(raw)
                    if (raw.isEmpty()) {
                        Toast.makeText(context, "已清空公网地址", Toast.LENGTH_SHORT).show()
                    } else if (vm.config.publicURL.isEmpty()) {
                        Toast.makeText(context, "请输入有效的公网地址", Toast.LENGTH_SHORT).show()
                    } else {
                        publicUrlInput.setText(vm.config.publicURL)
                        Toast.makeText(context, "已保存公网地址", Toast.LENGTH_SHORT).show()
                    }
                })
            }
            addView(row)
        })

        // 4. 局域网直连地址
        content.addView(sectionHeader("局域网直连地址"))
        content.addView(cardContainer().apply {
            lanListContainer = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
            addView(lanListContainer)

            lanUrlInput = styledInput("例如：192.168.1.8:8080").apply {
                inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
                imeOptions = EditorInfo.IME_ACTION_DONE
            }
            val addAction = {
                val ok = vm.addLANURL(lanUrlInput.text.toString())
                if (ok) {
                    lanUrlInput.setText("")
                } else {
                    Toast.makeText(this@SettingsActivity, "请输入有效的局域网地址", Toast.LENGTH_SHORT).show()
                }
            }
            lanUrlInput.setOnEditorActionListener { _, actionId, _ ->
                if (actionId == EditorInfo.IME_ACTION_DONE) {
                    addAction()
                    true
                } else {
                    false
                }
            }
            val addRow = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(8) }
                addView(lanUrlInput.apply {
                    layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginEnd = dp(8)
                    }
                })
                addView(secondaryButton("添加") { addAction() })
            }
            addView(addRow)

            pruneUnreachableLanBtn = secondaryButton("清理不可达地址") {
                vm.pruneUnreachableLANURLs()
            }.apply {
                visibility = View.GONE
                setTextColor(colorRes(R.color.agy_danger))
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(10) }
            }
            addView(pruneUnreachableLanBtn)

            addView(TextView(context).apply {
                text = "连上电脑后会自动更新当前局域网 IP 并淘汰过期地址；手动添加的地址与 HTTPS 内网域名会长期保留。"
                textSize = 12f
                setTextColor(colorRes(R.color.agy_text_secondary))
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(10) }
            })
        })

        // 5. 手机推送通知
        content.addView(sectionHeader("手机推送通知"))
        content.addView(cardContainer().apply {
            val (pRow, pSw) = switchRow("接收推送通知", vm.config.pushEnabled) { checked ->
                if (updatingSwitches) return@switchRow
                if (checked) {
                    PushManager.requestPermissionIfNeeded(this@SettingsActivity)
                }
                vm.setPushEnabled(checked)
            }
            pushSwitch = pSw
            addView(pRow)

            addView(dividerView())

            pushStatusText = TextView(context).apply {
                textSize = 13f
                setTextColor(colorRes(R.color.agy_text_secondary))
            }
            addView(pushStatusText)

            openNotifSettingsBtn = secondaryButton("前往系统设置开启通知权限") {
                openAppNotificationSettings()
            }.apply {
                visibility = View.GONE
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(10) }
            }
            addView(openNotifSettingsBtn)

            addView(secondaryButton("发送测试推送") {
                vm.sendTestPush()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(10) }
            })
        })

        // 6. 锁屏与通知栏实时状态
        content.addView(sectionHeader("锁屏与通知栏实时状态"))
        content.addView(cardContainer().apply {
            val (lRow, lSw) = switchRow("智能体实时状态通知", vm.config.liveActivityEnabled) { checked ->
                if (updatingSwitches) return@switchRow
                if (checked) {
                    PushManager.requestPermissionIfNeeded(this@SettingsActivity)
                }
                vm.setLiveActivityEnabled(checked)
            }
            liveStatusSwitch = lSw
            addView(lRow)

            addView(TextView(context).apply {
                text = "在通知栏持续显示智能体当前的执行进度和等待确认提醒。"
                textSize = 12f
                setTextColor(colorRes(R.color.agy_text_secondary))
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(6) }
            })

            addView(secondaryButton("发送测试状态通知") {
                vm.sendTestAgentStatus()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(12) }
            })
        })

        // 7. 离线界面缓存（对照 iOS NativeSettingsSheet.swift）
        content.addView(sectionHeader("离线界面缓存"))
        content.addView(cardContainer().apply {
            val (modeRow, modeSw) = switchRow("离线加速", vm.config.offlineModeEnabled) { checked ->
                if (updatingSwitches) return@switchRow
                vm.setOfflineModeEnabled(checked)
                finish()
            }
            offlineModeSwitch = modeSw
            addView(modeRow)

            offlineModeHintText = TextView(context).apply {
                textSize = 12f
                setTextColor(colorRes(R.color.agy_text_secondary))
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                ).apply { topMargin = dp(4) }
            }
            addView(offlineModeHintText)

            offlineCacheDetails = LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                addView(dividerView())

                offlineVersionText = TextView(context).apply {
                    textSize = 14f
                    setTypeface(typeface, Typeface.BOLD)
                    setTextColor(colorRes(R.color.agy_text_primary))
                }
                offlineSizeText = TextView(context).apply {
                    textSize = 12f
                    setTextColor(colorRes(R.color.agy_text_secondary))
                    layoutParams = LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT,
                    ).apply { topMargin = dp(4) }
                }
                addView(offlineVersionText)
                addView(offlineSizeText)

                offlineApplyBtn = primaryButton("立即切换到新版本") {
                    vm.applyPendingBundleUpdate()
                    finish()
                }.apply {
                    visibility = View.GONE
                    layoutParams = LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT,
                    ).apply { topMargin = dp(10) }
                }
                addView(offlineApplyBtn)

                val btnRow = LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                    layoutParams = LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT,
                        LinearLayout.LayoutParams.WRAP_CONTENT,
                    ).apply { topMargin = dp(10) }
                }
                offlineCheckBtn = secondaryButton("检查更新") {
                    vm.scope.launch { vm.checkOfflineBundleUpdate(force = true) }
                }.apply {
                    layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginEnd = dp(8)
                    }
                }
                btnRow.addView(offlineCheckBtn)
                btnRow.addView(secondaryButton("清理离线缓存") {
                    vm.clearOfflineBundleCache()
                }.apply {
                    layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
                })
                addView(btnRow)
            }
            addView(offlineCacheDetails)
        })

        // 8. 页面操作
        content.addView(sectionHeader("页面"))
        content.addView(cardContainer().apply {
            addView(secondaryButton("刷新当前页面") {
                vm.send(WebCommand.Reload)
                finish()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT,
                    LinearLayout.LayoutParams.WRAP_CONTENT,
                )
            })
        })

        val scroll = ScrollView(this).apply {
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f)
            addView(content)
        }
        root.addView(scroll)
        return root
    }

    private fun render(ui: AppUiState, push: PushManager.PushState) {
        // 当前连接
        val origin = ui.activeOrigin
        if (ui.isRouting) {
            activeStatusTitle.text = "正在检测可用线路…"
            activeStatusSub.text = origin ?: "请稍候"
        } else if (origin != null) {
            val kindText = if (ui.activeKind == RouteKind.LAN) "局域网直连" else "公网连接"
            val latencyText = ui.activeLatencyMs?.let { " · ${it}ms" }.orEmpty()
            activeStatusTitle.text = "$kindText$latencyText"
            activeStatusSub.text = origin
        } else {
            activeStatusTitle.text = "尚未连接服务器"
            activeStatusSub.text = "请确认地址配置正确，或点击下方重新测速"
        }
        recheckButton.isEnabled = !ui.isRouting
        recheckButton.text = if (ui.isRouting) "测速中…" else "重新测速"

        // 同步开关状态（避免触发循环回调）
        updatingSwitches = true
        if (preferLanSwitch.isChecked != ui.config.preferLAN) preferLanSwitch.isChecked = ui.config.preferLAN
        if (pushSwitch.isChecked != ui.config.pushEnabled) pushSwitch.isChecked = ui.config.pushEnabled
        if (liveStatusSwitch.isChecked != ui.config.liveActivityEnabled) {
            liveStatusSwitch.isChecked = ui.config.liveActivityEnabled
        }
        if (offlineModeSwitch.isChecked != ui.config.offlineModeEnabled) {
            offlineModeSwitch.isChecked = ui.config.offlineModeEnabled
        }
        updatingSwitches = false

        // 公网输入框仅在外部变更时同步，避免打断正在输入
        if (lastLoadedPublicUrl != ui.config.publicURL && !publicUrlInput.hasFocus()) {
            publicUrlInput.setText(ui.config.publicURL)
            lastLoadedPublicUrl = ui.config.publicURL
        }

        renderRoutes(ui)
        renderLanList(ui)
        renderPushStatus(ui, push)
        renderOfflineCache(ui)
    }

    private fun renderOfflineCache(ui: AppUiState) {
        val enabled = ui.config.offlineModeEnabled
        offlineModeHintText.text = if (enabled) {
            "开启后重开 App 可秒开界面，切换网络不刷新页面；若遇连接异常，关闭后改为直连在线网页。"
        } else {
            "当前已改为直连在线网页，与手机浏览器一致。重新开启可恢复秒开界面与无感切网。"
        }
        offlineCacheDetails.visibility = if (enabled) View.VISIBLE else View.GONE
        if (!enabled) return
        val ver = ui.offlineBundleVersion
        offlineVersionText.text = if (ver.isNullOrEmpty()) "当前状态：未缓存" else "当前版本：$ver"
        val sizeStr = formatCacheSize(ui.offlineBundleSizeBytes)
        val pending = ui.pendingUpdateVersion
        offlineSizeText.text = if (!pending.isNullOrEmpty()) {
            "缓存占用：$sizeStr · 发现新版本：$pending"
        } else {
            "缓存占用：$sizeStr · 切换网络或重开 App 无需重载网页"
        }
        offlineApplyBtn.visibility = if (!pending.isNullOrEmpty()) View.VISIBLE else View.GONE
        offlineCheckBtn.isEnabled = !ui.isCheckingBundleUpdate
        offlineCheckBtn.text = if (ui.isCheckingBundleUpdate) "检查中…" else "检查更新"
    }

    private fun formatCacheSize(bytes: Long): String = when {
        bytes <= 0L -> "0 KB"
        bytes < 1024L * 1024L -> "%.0f KB".format(bytes / 1024.0)
        else -> "%.1f MB".format(bytes / (1024.0 * 1024.0))
    }

    private fun renderRoutes(ui: AppUiState) {
        routesContainer.removeAllViews()
        val probes = ui.probeResults
        val all = ui.config.allOrigins
        if (probes.isEmpty() && all.isEmpty()) {
            routesContainer.addView(TextView(this).apply {
                text = "暂无已配置线路，请先在下方添加公网或局域网地址。"
                textSize = 13f
                setTextColor(colorRes(R.color.agy_text_secondary))
            })
            return
        }

        val items = if (probes.isNotEmpty()) {
            probes.map { p ->
                Triple(p.origin, p.kind, if (p.reachable) p.latencyMs?.let { "${it}ms" } ?: "可用" else "不可达") to p.reachable
            }
        } else {
            all.map { r -> Triple(r.origin, r.kind, "待测速") to true }
        }

        val reachableItems = items.filter { (info, reachable) ->
            reachable || ui.activeOrigin?.equals(info.first, ignoreCase = true) == true
        }
        val unreachableItems = items.filter { (info, reachable) ->
            !reachable && ui.activeOrigin?.equals(info.first, ignoreCase = true) != true
        }

        var rowIndex = 0
        fun addRouteRow(info: Triple<String, RouteKind, String>, reachable: Boolean) {
            if (rowIndex > 0) routesContainer.addView(dividerView())
            rowIndex++
            val (origin, kind, statusLabel) = info
            val isActive = ui.activeOrigin?.equals(origin, ignoreCase = true) == true
            val row = LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(2), dp(6), dp(2), dp(6))
                isClickable = true
                setOnClickListener {
                    performConfirmHaptic()
                    vm.requestSwitchRoute(origin)
                }

                val left = LinearLayout(context).apply {
                    orientation = LinearLayout.VERTICAL
                    layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginEnd = dp(8)
                    }
                    addView(TextView(context).apply {
                        text = if (kind == RouteKind.LAN) "局域网直连" else "公网地址"
                        textSize = 14f
                        setTypeface(typeface, Typeface.BOLD)
                        setTextColor(colorRes(R.color.agy_text_primary))
                    })
                    addView(TextView(context).apply {
                        text = origin
                        textSize = 12f
                        setTextColor(colorRes(R.color.agy_text_secondary))
                        maxLines = 1
                        ellipsize = TextUtils.TruncateAt.MIDDLE
                    })
                }
                addView(left)

                if (isActive) {
                    addView(TextView(context).apply {
                        text = "当前"
                        textSize = 11f
                        setTypeface(typeface, Typeface.BOLD)
                        setTextColor(colorRes(R.color.agy_accent_text))
                        background = roundedBg(R.color.agy_success, radiusDp = 999)
                        setPadding(dp(8), dp(3), dp(8), dp(3))
                        layoutParams = LinearLayout.LayoutParams(
                            LinearLayout.LayoutParams.WRAP_CONTENT,
                            LinearLayout.LayoutParams.WRAP_CONTENT,
                        ).apply { marginEnd = dp(8) }
                    })
                }

                addView(TextView(context).apply {
                    text = statusLabel
                    textSize = 13f
                    setTextColor(
                        colorRes(if (reachable) R.color.agy_text_secondary else R.color.agy_danger),
                    )
                })
            }
            routesContainer.addView(row)
        }

        reachableItems.forEach { (info, reachable) -> addRouteRow(info, reachable) }
        if (unreachableItems.isNotEmpty()) {
            if (reachableItems.isEmpty()) {
                unreachableItems.forEach { (info, reachable) -> addRouteRow(info, reachable) }
            } else {
                if (rowIndex > 0) routesContainer.addView(dividerView())
                rowIndex++
                val toggleRow = LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    setPadding(dp(2), dp(8), dp(2), dp(8))
                    isClickable = true
                    setOnClickListener {
                        showUnreachableRoutes = !showUnreachableRoutes
                        renderRoutes(ui)
                    }
                    addView(TextView(context).apply {
                        text = "不可达线路（${unreachableItems.size} 个）"
                        textSize = 13f
                        setTextColor(colorRes(R.color.agy_text_secondary))
                        layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
                    })
                    addView(TextView(context).apply {
                        text = if (showUnreachableRoutes) "收起 ▴" else "展开 ▾"
                        textSize = 12f
                        setTextColor(colorRes(R.color.agy_text_secondary))
                    })
                }
                routesContainer.addView(toggleRow)
                if (showUnreachableRoutes) {
                    unreachableItems.forEach { (info, reachable) -> addRouteRow(info, reachable) }
                }
            }
        }
    }

    private fun renderLanList(ui: AppUiState) {
        lanListContainer.removeAllViews()
        val lans = ui.config.lanURLs
        if (lans.isEmpty()) {
            pruneUnreachableLanBtn.visibility = View.GONE
            lanListContainer.addView(TextView(this).apply {
                text = "暂无局域网地址"
                textSize = 13f
                setTextColor(colorRes(R.color.agy_text_secondary))
                setPadding(0, 0, 0, dp(4))
            })
            return
        }
        lans.forEachIndexed { idx, origin ->
            if (idx > 0) lanListContainer.addView(dividerView())
            val row = LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                addView(TextView(context).apply {
                    text = origin
                    textSize = 14f
                    setTextColor(colorRes(R.color.agy_text_primary))
                    maxLines = 1
                    ellipsize = TextUtils.TruncateAt.MIDDLE
                    layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginEnd = dp(8)
                    }
                })
                addView(TextView(context).apply {
                    text = "删除"
                    textSize = 13f
                    setTypeface(typeface, Typeface.BOLD)
                    setTextColor(colorRes(R.color.agy_danger))
                    setPadding(dp(10), dp(6), dp(4), dp(6))
                    setOnClickListener { vm.removeLANURL(origin) }
                })
            }
            lanListContainer.addView(row)
        }
        val pruneableCount = vm.pruneableUnreachableLANOrigins(ui).size
        pruneUnreachableLanBtn.visibility = if (pruneableCount > 0) View.VISIBLE else View.GONE
        if (pruneableCount > 0) {
            pruneUnreachableLanBtn.text = "清理不可达地址（${pruneableCount} 个）"
        }
    }

    private fun renderPushStatus(ui: AppUiState, push: PushManager.PushState) {
        val statusMsg = when {
            !ui.config.pushEnabled -> "当前状态：已关闭"
            !PushManager.isFirebaseAvailable -> "当前状态：此安装包未内置推送配置，暂不支持远程通知"
            !push.permissionGranted -> "当前状态：系统通知权限未开启，请先在系统设置中允许通知"
            push.serverConfigured == true -> "当前状态：已就绪，锁屏可接收提醒"
            push.serverConfigured == false -> "当前状态：手机已登记，请在电脑端配置推送服务后重启生效"
            !push.registrationError.isNullOrBlank() -> "当前状态：${push.registrationError}"
            else -> "当前状态：正在连接推送服务…"
        }
        pushStatusText.text = statusMsg
        val showSysBtn = (ui.config.pushEnabled || ui.config.liveActivityEnabled) && !push.permissionGranted
        openNotifSettingsBtn.visibility = if (showSysBtn) View.VISIBLE else View.GONE
    }

    companion object {
        fun intent(context: Context) = Intent(context, SettingsActivity::class.java)
    }
}
