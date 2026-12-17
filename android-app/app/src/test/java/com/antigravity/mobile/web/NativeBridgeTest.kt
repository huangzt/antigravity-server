package com.antigravity.mobile.web

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** 验证 NativeBridge 的方法表、状态字段和事件名与 iOS 及 client.js 完全对齐。 */
class NativeBridgeTest {

    @Test
    fun shimJsExposesAllMethodsExpectedByClientJsAndIos() {
        val js = NativeBridge.SHIM_JS
        val requiredTokens = listOf(
            "window.__agyNativeApp",
            "window.__agyNativeAndroid",
            "isNative: true",
            """platform: "android"""",
            "copyText:",
            "openSettings:",
            "sendTestPush:",
            "setPushEnabled:",
            "switchRoute:",
            "getState:",
            "_updateState:",
            "apnsEnabled",
            "apnsReady",
            "apnsHint",
            "agy-native-state-change",
        )
        for (token in requiredTokens) {
            assertTrue("SHIM_JS 缺少必要符号: $token", js.contains(token))
        }
    }

    @Test
    fun bridgeStateJsonMatchesClientJsKeys() {
        val state = NativeBridge.State(
            apnsEnabled = true,
            apnsReady = true,
            apnsHint = "已就绪",
        )
        val obj = JSONObject(state.toJson())
        assertTrue(obj.getBoolean("apnsEnabled"))
        assertTrue(obj.getBoolean("apnsReady"))
        assertEquals("已就绪", obj.getString("apnsHint"))

        val defaultObj = JSONObject(NativeBridge.State().toJson())
        assertTrue(defaultObj.getBoolean("apnsEnabled"))
        assertFalse(defaultObj.getBoolean("apnsReady"))
        assertEquals("", defaultObj.getString("apnsHint"))
    }
}
