# 保留注入给 WebView 的 JS 接口（NativeBridge 上的 @JavascriptInterface 方法）
-keepclassmembers class com.antigravity.mobile.web.NativeBridge {
    @android.webkit.JavascriptInterface <methods>;
}
