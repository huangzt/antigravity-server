package com.antigravity.mobile.web

import android.content.Intent
import android.os.Bundle
import android.widget.FrameLayout
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.enableEdgeToEdge
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.antigravity.mobile.AntigravityApp
import com.antigravity.mobile.AppViewModel
import com.antigravity.mobile.WebCommand
import com.antigravity.mobile.push.PushManager
import com.antigravity.mobile.ui.OnboardingActivity
import com.antigravity.mobile.ui.SettingsActivity
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

/** 主界面：边到边全屏 WebView。对照 iOS ContentView.swift。 */
class MainActivity : ComponentActivity(), WebShell.Listener, NativeBridge.Callbacks {

    private val vm: AppViewModel
        get() = AntigravityApp.instance.appViewModel

    private lateinit var shell: WebShell
    private lateinit var bridge: NativeBridge

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        shell = WebShell(this, this)
        bridge = NativeBridge(this)
        shell.installBridge(bridge)
        // TODO(webshell): 把系统栏/刘海 insets 以 CSS 变量注入网页（WebView 不一定提供 env(safe-area-inset-*)）
        setContentView(FrameLayout(this).apply { addView(shell.webView) })

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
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
                launch {
                    vm.state.map { it.toastMessage }.distinctUntilChanged().collect { msg ->
                        if (msg != null) {
                            Toast.makeText(this@MainActivity, msg, Toast.LENGTH_SHORT).show()
                            vm.clearToast()
                        }
                    }
                }
            }
        }

        handleIntent(intent)
        // TODO(push): PushManager.requestPermissionIfNeeded(this)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIntent(intent)
    }

    private fun handleIntent(intent: Intent?) {
        if (PushManager.handleNotificationIntent(intent)) vm.openPendingDeepLinkIfPossible()
        intent?.data?.let(vm::handleIncomingUri)
    }

    override fun onResume() {
        super.onResume()
        shell.onResume()
        if (!vm.config.hasAnyRoute) {
            startActivity(OnboardingActivity.intent(this))
            return
        }
        if (shell.currentUrl() == null) vm.initialUrl()?.let(shell::load)
        vm.onForeground()
    }

    override fun onPause() {
        shell.onPause()
        vm.onBackground()
        super.onPause()
    }

    override fun onDestroy() {
        shell.destroy()
        super.onDestroy()
    }

    private fun apply(command: WebCommand) {
        when (command) {
            is WebCommand.Load -> shell.load(command.url)
            is WebCommand.NavigateInPlace -> shell.navigateInPlace(command.path, command.fallbackOrigin)
            WebCommand.Reload -> shell.reload()
            is WebCommand.SyncBridgeState -> bridge.pushState(shell.webView, command.state)
            is WebCommand.AutoSubmitEnrollment -> shell.autoSubmitEnrollmentFormIfMatches(command.token)
        }
    }

    // ---- WebShell.Listener ----

    override fun onPageLoaded(url: String) = vm.onPageLoaded(url)

    override fun onPageLoadFailed(url: String?, description: String?) = vm.onPageLoadFailed(url, description)

    override fun onUrlChanged(url: String) = vm.onUrlChanged(url)

    override fun onRenderProcessGone() = recreate()

    // ---- NativeBridge.Callbacks ----

    override fun onCopyText(text: String) {
        // TODO(webshell): ClipboardManager 写入 + 触感反馈（对照 iOS UIPasteboard + haptic）
    }

    override fun onOpenSettings() = startActivity(SettingsActivity.intent(this))

    override fun onSendTestPush() = vm.sendTestPush()

    override fun onSetPushEnabled(enabled: Boolean) = vm.setPushEnabled(enabled)

    override fun onSwitchRoute(origin: String) = vm.requestSwitchRoute(origin)
}
