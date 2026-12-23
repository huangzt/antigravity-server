package com.antigravity.mobile.web

import android.Manifest
import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Bundle
import android.provider.MediaStore
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.webkit.PermissionRequest
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.updatePadding
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.antigravity.mobile.AntigravityApp
import com.antigravity.mobile.AppUiState
import com.antigravity.mobile.AppViewModel
import com.antigravity.mobile.BuildConfig
import com.antigravity.mobile.R
import com.antigravity.mobile.WebCommand
import com.antigravity.mobile.push.PushManager
import com.antigravity.mobile.ui.OnboardingActivity
import com.antigravity.mobile.ui.SettingsActivity
import com.antigravity.mobile.ui.colorRes
import com.antigravity.mobile.ui.dp
import com.antigravity.mobile.ui.performConfirmHaptic
import com.antigravity.mobile.ui.primaryButton
import com.antigravity.mobile.ui.roundedBg
import com.antigravity.mobile.ui.secondaryButton
import kotlinx.coroutines.launch
import java.io.File

/** 主界面：边到边全屏 WebView，含离线/明文拦截提示层、悬浮胶囊提示、文件上传与媒体权限。对照 iOS ContentView.swift。 */
class MainActivity : ComponentActivity(), WebShell.Listener, NativeBridge.Callbacks {

    private val vm: AppViewModel
        get() = AntigravityApp.instance.appViewModel

    private lateinit var rootContainer: FrameLayout
    private lateinit var webHost: FrameLayout
    private lateinit var offlineOverlay: LinearLayout
    private lateinit var retryButton: Button
    private lateinit var cleartextOverlay: LinearLayout
    private lateinit var cleartextDetailText: TextView
    private lateinit var updateBanner: LinearLayout
    private lateinit var toastBanner: LinearLayout
    private lateinit var toastLabel: TextView

    private lateinit var shell: WebShell
    private lateinit var bridge: NativeBridge

    private var requestedPushPermissionOnce = false
    private var pendingFileCallback: ValueCallback<Array<Uri>>? = null
    private var pendingCameraUri: Uri? = null
    private var pendingWebPermissionRequest: PermissionRequest? = null

    private val fileChooserLauncher = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val callback = pendingFileCallback
        pendingFileCallback = null
        val cameraUri = pendingCameraUri
        pendingCameraUri = null
        if (callback == null) return@registerForActivityResult

        val uris = extractChosenUris(result.resultCode, result.data, cameraUri)
        callback.onReceiveValue(uris)
    }

    private val mediaPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions(),
    ) { grants ->
        val req = pendingWebPermissionRequest
        pendingWebPermissionRequest = null
        if (req == null) return@registerForActivityResult
        grantAllowedWebResources(req, grants)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)

        buildRootViews()
        attachFreshWebShell()
        setContentView(rootContainer)

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (cleartextOverlay.visibility == View.VISIBLE) {
                    cleartextOverlay.visibility = View.GONE
                    return
                }
                if (!shell.goBack()) {
                    isEnabled = false
                    onBackPressedDispatcher.onBackPressed()
                    isEnabled = true
                }
            }
        })

        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                launch { vm.webCommands.collect(::apply) }
                launch { vm.state.collect(::renderState) }
            }
        }

        handleIntent(intent)
        maybeRequestPushPermissionOnLaunch()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIntent(intent)
    }

    private fun handleIntent(intent: Intent?) {
        if (PushManager.handleNotificationIntent(intent)) {
            vm.openPendingDeepLinkIfPossible()
        }
        intent?.data?.let(vm::handleIncomingUri)
    }

    override fun onResume() {
        super.onResume()
        shell.onResume()
        syncAllowedOrigins(vm.state.value)
        if (!vm.config.hasAnyRoute) {
            startActivity(OnboardingActivity.intent(this))
            return
        }
        maybeRequestPushPermissionOnLaunch()
        vm.onForeground()
    }

    override fun onPause() {
        shell.onPause()
        vm.onBackground()
        super.onPause()
    }

    override fun onDestroy() {
        pendingFileCallback?.onReceiveValue(null)
        pendingFileCallback = null
        pendingWebPermissionRequest?.deny()
        pendingWebPermissionRequest = null
        shell.destroy()
        super.onDestroy()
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

    private fun maybeRequestPushPermissionOnLaunch() {
        if (requestedPushPermissionOnce) return
        if (!vm.config.hasAnyRoute) return
        if (vm.config.pushEnabled || vm.config.liveActivityEnabled) {
            requestedPushPermissionOnce = true
            PushManager.requestPermissionIfNeeded(this)
        }
    }

    private fun buildRootViews() {
        rootContainer = FrameLayout(this).apply {
            setBackgroundColor(colorRes(R.color.agy_background))
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
        }

        webHost = FrameLayout(this).apply {
            layoutParams = FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT,
            )
        }
        rootContainer.addView(webHost)

        offlineOverlay = buildOfflineOverlay().also {
            it.visibility = View.GONE
            rootContainer.addView(it)
        }

        cleartextOverlay = buildCleartextOverlay().also {
            it.visibility = View.GONE
            rootContainer.addView(it)
        }

        updateBanner = buildUpdateBanner().also {
            it.visibility = View.GONE
            rootContainer.addView(it)
        }

        toastBanner = buildToastBanner().also {
            it.visibility = View.GONE
            rootContainer.addView(it)
        }

        // 边到边全屏同时正确避让状态栏、刘海、底部手势条与软键盘（输入框不被键盘遮挡）；
        // 返回 CONSUMED 防止 Chromium WebView 再次收到同一份 insets 导致 env(safe-area-inset-top) 叠成双倍空白。
        ViewCompat.setOnApplyWindowInsetsListener(rootContainer) { _, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or
                    WindowInsetsCompat.Type.displayCutout() or
                    WindowInsetsCompat.Type.ime(),
            )
            webHost.updatePadding(bars.left, bars.top, bars.right, bars.bottom)
            offlineOverlay.updatePadding(bars.left + dp(24), bars.top + dp(24), bars.right + dp(24), bars.bottom + dp(24))
            cleartextOverlay.updatePadding(bars.left + dp(24), bars.top + dp(24), bars.right + dp(24), bars.bottom + dp(24))
            (updateBanner.layoutParams as FrameLayout.LayoutParams).topMargin = bars.top + dp(10)
            updateBanner.requestLayout()
            (toastBanner.layoutParams as FrameLayout.LayoutParams).topMargin = bars.top + dp(10)
            toastBanner.requestLayout()
            WindowInsetsCompat.CONSUMED
        }
        ViewCompat.requestApplyInsets(rootContainer)
    }

    private fun buildOfflineOverlay(): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        setBackgroundColor(colorRes(R.color.agy_background))
        isClickable = true
        isFocusable = true
        layoutParams = FrameLayout.LayoutParams(
            FrameLayout.LayoutParams.MATCH_PARENT,
            FrameLayout.LayoutParams.MATCH_PARENT,
        )

        addView(TextView(context).apply {
            text = "!"
            textSize = 26f
            gravity = Gravity.CENTER
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(colorRes(R.color.agy_accent_text))
            background = GradientDrawable().apply {
                shape = GradientDrawable.OVAL
                setColor(colorRes(R.color.agy_warning))
            }
            layoutParams = LinearLayout.LayoutParams(dp(52), dp(52)).apply {
                bottomMargin = dp(16)
            }
        })

        addView(TextView(context).apply {
            text = "暂时无法连接到电脑"
            textSize = 20f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(colorRes(R.color.agy_text_primary))
            gravity = Gravity.CENTER
        })

        addView(TextView(context).apply {
            text = "请确认电脑端服务正在运行，或检查当前 Wi-Fi、蜂窝网络与地址配置。"
            textSize = 14f
            setTextColor(colorRes(R.color.agy_text_secondary))
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = dp(8)
                bottomMargin = dp(20)
            }
        })

        val actions = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
        }
        retryButton = primaryButton("重试连接") {
            vm.scope.launch {
                vm.evaluateAndConnect(forceSwitch = true, showToastOnSwitch = true)
            }
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                marginEnd = dp(12)
            }
            minWidth = dp(116)
        }
        actions.addView(retryButton)
        actions.addView(secondaryButton("网络设置") {
            startActivity(SettingsActivity.intent(this@MainActivity))
        })
        addView(actions)
    }

    private fun buildCleartextOverlay(): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        gravity = Gravity.CENTER
        setBackgroundColor(colorRes(R.color.agy_background))
        isClickable = true
        isFocusable = true
        layoutParams = FrameLayout.LayoutParams(
            FrameLayout.LayoutParams.MATCH_PARENT,
            FrameLayout.LayoutParams.MATCH_PARENT,
        )

        addView(TextView(context).apply {
            text = "已拦截不安全的连接"
            textSize = 20f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(colorRes(R.color.agy_text_primary))
            gravity = Gravity.CENTER
        })

        cleartextDetailText = TextView(context).apply {
            text = "为了保护账号安全，公网地址只支持加密访问（HTTPS），局域网地址才允许直接访问。"
            textSize = 14f
            setTextColor(colorRes(R.color.agy_text_secondary))
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = dp(8)
                bottomMargin = dp(20)
            }
        }
        addView(cleartextDetailText)

        val actions = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
        }
        actions.addView(primaryButton("网络设置") {
            cleartextOverlay.visibility = View.GONE
            startActivity(SettingsActivity.intent(this@MainActivity))
        }.apply {
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply {
                marginEnd = dp(12)
            }
        })
        actions.addView(secondaryButton("返回") {
            cleartextOverlay.visibility = View.GONE
        })
        addView(actions)
    }

    private fun buildUpdateBanner(): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        background = roundedBg(R.color.agy_toast_bg, radiusDp = 999, strokeColorRes = R.color.agy_divider)
        elevation = dp(6).toFloat()
        setPadding(dp(14), dp(8), dp(10), dp(8))
        layoutParams = FrameLayout.LayoutParams(
            FrameLayout.LayoutParams.WRAP_CONTENT,
            FrameLayout.LayoutParams.WRAP_CONTENT,
            Gravity.TOP or Gravity.CENTER_HORIZONTAL,
        ).apply {
            marginStart = dp(16)
            marginEnd = dp(16)
        }

        addView(TextView(context).apply {
            text = "界面有新版本"
            textSize = 13f
            setTextColor(colorRes(R.color.agy_text_primary))
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = dp(10) }
        })

        addView(TextView(context).apply {
            text = "立即更新"
            textSize = 13f
            setTypeface(typeface, Typeface.BOLD)
            setTextColor(colorRes(R.color.agy_accent))
            setPadding(dp(6), dp(2), dp(6), dp(2))
            setOnClickListener { vm.applyPendingBundleUpdate() }
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = dp(6) }
        })

        addView(TextView(context).apply {
            text = "×"
            textSize = 16f
            setTextColor(colorRes(R.color.agy_text_secondary))
            setPadding(dp(6), 0, dp(4), 0)
            contentDescription = "稍后更新"
            setOnClickListener { vm.dismissPendingUpdateBanner() }
        })
    }

    private fun buildToastBanner(): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        background = roundedBg(R.color.agy_toast_bg, radiusDp = 999, strokeColorRes = R.color.agy_divider)
        elevation = dp(6).toFloat()
        setPadding(dp(14), dp(9), dp(14), dp(9))
        layoutParams = FrameLayout.LayoutParams(
            FrameLayout.LayoutParams.WRAP_CONTENT,
            FrameLayout.LayoutParams.WRAP_CONTENT,
            Gravity.TOP or Gravity.CENTER_HORIZONTAL,
        ).apply {
            marginStart = dp(16)
            marginEnd = dp(16)
        }

        addView(View(context).apply {
            background = GradientDrawable().apply {
                shape = GradientDrawable.OVAL
                setColor(colorRes(R.color.agy_success))
            }
            layoutParams = LinearLayout.LayoutParams(dp(7), dp(7)).apply {
                marginEnd = dp(8)
            }
        })

        toastLabel = TextView(context).apply {
            textSize = 13f
            setTextColor(colorRes(R.color.agy_text_primary))
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
        }
        addView(toastLabel)
    }

    private fun attachFreshWebShell() {
        webHost.removeAllViews()
        shell = WebShell(this, this)
        bridge = NativeBridge(
            callbacks = this,
            allowedOriginsProvider = { shell.getAllowedOrigins() },
            currentUrlProvider = { shell.currentUrl() },
        )
        syncAllowedOrigins(vm.state.value)
        shell.installBridge(bridge)
        // 双保险：避免 WebView 自身再将系统栏 insets 映射进 CSS env(safe-area-inset-*)
        ViewCompat.setOnApplyWindowInsetsListener(shell.webView) { _, _ -> WindowInsetsCompat.CONSUMED }
        webHost.addView(shell.webView)
    }

    private fun syncAllowedOrigins(state: AppUiState) {
        val origins = buildSet {
            state.config.allOrigins.forEach { add(it.origin) }
            state.activeOrigin?.let { add(it) }
            state.config.lastActiveOrigin?.let { add(it) }
            state.gatewayBaseOrigin?.let { add(it) }
            vm.gatewayBaseOrigin?.let { add(it) }
        }
        shell.setAllowedOrigins(origins)
    }

    private fun renderState(state: AppUiState) {
        syncAllowedOrigins(state)

        offlineOverlay.visibility = if (state.isOffline && state.config.hasAnyRoute) View.VISIBLE else View.GONE
        retryButton.text = if (state.isRouting) "连接中…" else "重试连接"
        retryButton.isEnabled = !state.isRouting
        updateBanner.visibility = if (state.showPendingUpdateBanner) View.VISIBLE else View.GONE

        val msg = state.toastMessage
        if (msg.isNullOrBlank()) {
            toastBanner.visibility = View.GONE
        } else {
            toastLabel.text = msg
            toastBanner.visibility = View.VISIBLE
        }
    }

    private fun apply(command: WebCommand) {
        when (command) {
            is WebCommand.ConfigureLocalGateway -> {
                val merged = shell.getAllowedOrigins() + command.baseOrigin
                shell.setAllowedOrigins(merged)
                shell.configureLocalGateway(command.baseOrigin, command.gateCookieName, command.gateToken)
            }
            is WebCommand.Load -> {
                cleartextOverlay.visibility = View.GONE
                shell.load(command.url)
            }
            is WebCommand.NavigateInPlace -> {
                cleartextOverlay.visibility = View.GONE
                shell.navigateInPlace(command.path, command.fallbackOrigin)
            }
            WebCommand.NotifyNetworkRecovered -> shell.notifyNetworkRecovered()
            WebCommand.Reload -> {
                cleartextOverlay.visibility = View.GONE
                shell.reload()
            }
            is WebCommand.SyncBridgeState -> bridge.pushState(shell.webView, command.state)
            is WebCommand.AutoSubmitEnrollment -> shell.autoSubmitEnrollmentFormIfMatches(command.token)
        }
    }

    // ---- WebShell.Listener ----

    override fun onPageStarted(url: String) {
        cleartextOverlay.visibility = View.GONE
    }

    override fun onPageLoaded(url: String) = vm.onPageLoaded(url)

    override fun onPageLoadFailed(url: String?, description: String?) = vm.onPageLoadFailed(url, description)

    override fun onUrlChanged(url: String) = vm.onUrlChanged(url)

    override fun onCleartextBlocked(url: String) {
        cleartextDetailText.text = "为了保护账号安全，公网地址只支持加密访问（HTTPS），已拦截：$url"
        cleartextOverlay.visibility = View.VISIBLE
        vm.showToast("已拒绝通过不安全的明文连接访问公网地址，请改用 HTTPS")
    }

    override fun onOpenExternalUrl(url: String) {
        runCatching {
            startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
        }.onFailure {
            vm.showToast("无法打开该外部链接")
        }
    }

    override fun onDeepLinkUri(uri: Uri) = vm.handleIncomingUri(uri)

    override fun onShowFileChooser(
        filePathCallback: ValueCallback<Array<Uri>>,
        params: WebChromeClient.FileChooserParams,
    ): Boolean {
        pendingFileCallback?.onReceiveValue(null)
        pendingFileCallback = filePathCallback
        pendingCameraUri = null

        val contentIntent = Intent(Intent.ACTION_GET_CONTENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            val accepts = params.acceptTypes?.filter { it.isNotBlank() }.orEmpty()
            type = if (accepts.size == 1 && accepts[0].contains('/')) accepts[0] else "*/*"
            if (accepts.size > 1) {
                putExtra(Intent.EXTRA_MIME_TYPES, accepts.toTypedArray())
            }
            if (params.mode == WebChromeClient.FileChooserParams.MODE_OPEN_MULTIPLE) {
                putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
            }
        }

        val initialIntents = mutableListOf<Intent>()
        val wantsImage = params.acceptTypes.isNullOrEmpty() ||
            params.acceptTypes.any { it.isBlank() || it.startsWith("image/") || it == "*/*" }
        if (wantsImage) {
            createCameraCaptureIntent()?.let { initialIntents.add(it) }
        }

        val chooser = Intent(Intent.ACTION_CHOOSER).apply {
            putExtra(Intent.EXTRA_INTENT, contentIntent)
            putExtra(Intent.EXTRA_TITLE, "选择文件或拍照")
            if (initialIntents.isNotEmpty()) {
                putExtra(Intent.EXTRA_INITIAL_INTENTS, initialIntents.toTypedArray())
            }
        }

        return try {
            fileChooserLauncher.launch(chooser)
            true
        } catch (_: Throwable) {
            pendingFileCallback?.onReceiveValue(null)
            pendingFileCallback = null
            pendingCameraUri = null
            false
        }
    }

    private fun createCameraCaptureIntent(): Intent? {
        val hasCamera = packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY)
        if (!hasCamera) return null
        val cameraGranted = ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) ==
            PackageManager.PERMISSION_GRANTED
        if (!cameraGranted) return null

        val dir = File(cacheDir, "uploads").apply { mkdirs() }
        val photoFile = File(dir, "photo_${System.currentTimeMillis()}.jpg")
        val uri = runCatching {
            FileProvider.getUriForFile(this, "${BuildConfig.APPLICATION_ID}.fileprovider", photoFile)
        }.getOrNull() ?: return null
        pendingCameraUri = uri
        return Intent(MediaStore.ACTION_IMAGE_CAPTURE).apply {
            putExtra(MediaStore.EXTRA_OUTPUT, uri)
            addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION or Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
    }

    private fun extractChosenUris(resultCode: Int, data: Intent?, cameraUri: Uri?): Array<Uri>? {
        if (resultCode != Activity.RESULT_OK) return null
        if (data == null || (data.data == null && data.clipData == null)) {
            return cameraUri?.let { arrayOf(it) }
        }
        val results = mutableListOf<Uri>()
        data.clipData?.let { clip ->
            for (i in 0 until clip.itemCount) {
                clip.getItemAt(i)?.uri?.let(results::add)
            }
        }
        data.data?.let { uri ->
            if (uri !in results) results.add(uri)
        }
        return if (results.isNotEmpty()) results.toTypedArray() else cameraUri?.let { arrayOf(it) }
    }

    override fun onWebPermissionRequest(request: PermissionRequest) {
        if (!WebPolicy.isTrustedOrigin(request.origin?.toString(), shell.getAllowedOrigins())) {
            request.deny()
            return
        }
        val neededPermissions = mutableListOf<String>()
        if (PermissionRequest.RESOURCE_AUDIO_CAPTURE in request.resources) {
            neededPermissions.add(Manifest.permission.RECORD_AUDIO)
        }
        if (PermissionRequest.RESOURCE_VIDEO_CAPTURE in request.resources) {
            neededPermissions.add(Manifest.permission.CAMERA)
        }
        if (neededPermissions.isEmpty()) {
            request.deny()
            return
        }

        val missing = neededPermissions.filter {
            ContextCompat.checkSelfPermission(this, it) != PackageManager.PERMISSION_GRANTED
        }
        if (missing.isEmpty()) {
            request.grant(request.resources)
            return
        }

        pendingWebPermissionRequest?.deny()
        pendingWebPermissionRequest = request
        mediaPermissionLauncher.launch(missing.toTypedArray())
    }

    private fun grantAllowedWebResources(request: PermissionRequest, grants: Map<String, Boolean>) {
        val grantedResources = request.resources.filter { res ->
            when (res) {
                PermissionRequest.RESOURCE_AUDIO_CAPTURE ->
                    grants[Manifest.permission.RECORD_AUDIO] == true ||
                        ContextCompat.checkSelfPermission(this, Manifest.permission.RECORD_AUDIO) ==
                        PackageManager.PERMISSION_GRANTED
                PermissionRequest.RESOURCE_VIDEO_CAPTURE ->
                    grants[Manifest.permission.CAMERA] == true ||
                        ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) ==
                        PackageManager.PERMISSION_GRANTED
                else -> false
            }
        }
        if (grantedResources.isNotEmpty()) {
            request.grant(grantedResources.toTypedArray())
        } else {
            request.deny()
            vm.showToast("未获得麦克风或相机权限")
        }
    }

    override fun onRenderProcessGone() {
        val reloadUrl = vm.currentUrl ?: vm.fallbackReloadUrl()
        shell.destroy()
        attachFreshWebShell()
        vm.scope.launch {
            if (vm.config.offlineModeEnabled) {
                vm.ensureGatewayStartedAndRecoverIfNeeded()
            }
            if (reloadUrl != null) shell.load(reloadUrl)
        }
    }

    // ---- NativeBridge.Callbacks ----

    override fun onCopyText(text: String) {
        val clipboard = getSystemService(ClipboardManager::class.java)
        clipboard?.setPrimaryClip(ClipData.newPlainText("Antigravity", text))
        rootContainer.performConfirmHaptic()
    }

    override fun onOpenSettings() = startActivity(SettingsActivity.intent(this))

    override fun onSendTestPush() = vm.sendTestPush()

    override fun onSetPushEnabled(enabled: Boolean) {
        if (enabled) {
            PushManager.requestPermissionIfNeeded(this)
        }
        vm.setPushEnabled(enabled)
    }

    override fun onSwitchRoute(origin: String) = vm.requestSwitchRoute(origin)
}
