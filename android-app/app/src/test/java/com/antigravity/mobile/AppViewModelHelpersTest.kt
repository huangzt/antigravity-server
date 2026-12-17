package com.antigravity.mobile

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** AppViewModel 里不依赖 Android 的纯逻辑（深链解析、扫码 query 解析）。 */
class AppViewModelHelpersTest {

    @Test fun incomingPathMatchesIosHandleIncomingURL() {
        assertEquals("/c/abc", AppViewModel.incomingPathFor("antigravity", "c", listOf("abc")))
        assertEquals("/c/abc", AppViewModel.incomingPathFor("Antigravity", "CASCADE", listOf("abc", "extra")))
        assertEquals("/", AppViewModel.incomingPathFor("antigravity", "home", emptyList()))
        assertNull(AppViewModel.incomingPathFor("antigravity", "c", emptyList()))
        assertNull(AppViewModel.incomingPathFor("antigravity", "settings", emptyList()))
        assertNull(AppViewModel.incomingPathFor("https", "c", listOf("abc")))
        assertNull(AppViewModel.incomingPathFor(null, null, emptyList()))
    }

    @Test fun queryParamDecodes() {
        assertEquals("abc+/=", AppViewModel.queryParam("x=1&t=abc%2B%2F%3D", "t"))
        assertEquals("", AppViewModel.queryParam("t", "t"))
        assertNull(AppViewModel.queryParam("x=1", "t"))
        assertNull(AppViewModel.queryParam(null, "t"))
    }
}
