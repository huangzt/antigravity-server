# Antigravity Mobile（原生 Android 壳）

`antigravity-server` 的 Android 原生壳：Kotlin + 系统 WebView，功能对齐 `ios-app/`（全屏无浏览器栏、局域网 ↔ 公网自动选线与免密交接、FCM 推送深链、原生剪贴板/触感、Agent 运行状态通知）。

- 包名 `com.antigravity.mobile`，minSdk 26，targetSdk 36，compileSdk 36.1（Android 16 QPR2）
- AGP 9.3.1 / Kotlin 2.2.10 / Gradle 9.7.1（wrapper），JDK 17
- UI：纯 Android View（`ComponentActivity` + 平台 `Theme.Material`），不引入 Compose / AppCompat / Material Components

## 编译

前置：JDK 17、Android SDK（需装 `platforms;android-36.1` 与 build-tools 36.x）。

```bash
cd android-app
# 指定 SDK 位置（二选一）
export ANDROID_HOME=$HOME/Library/Android/sdk
# 或者：echo "sdk.dir=$HOME/Library/Android/sdk" > local.properties   # 已在 .gitignore

./gradlew assembleDebug
# 产物：app/build/outputs/apk/debug/app-debug.apk

# 安装到已连接的设备
./gradlew installDebug
```

### FCM 推送（可选）

把 Firebase 控制台下载的 `google-services.json` 放到 `android-app/app/`（或 `app/src/debug/`、`app/src/release/`），构建时会自动启用 `com.google.gms.google-services` 插件。**没有这个文件也能正常编译运行**，此时 `BuildConfig.HAS_FIREBASE_CONFIG = false`，推送功能自动降级。`google-services.json` 已被 `.gitignore` 忽略，切勿提交。

## 目录结构

```
app/src/main/java/com/antigravity/mobile/
├── AntigravityApp.kt        应用入口（对照 AntigravityMobileApp.swift + AppDelegate.swift）
├── AppViewModel.kt          进程级状态中心 + WebCommand（对照 AppViewModel.swift）
├── model/
│   ├── ServerConfig.kt      公网/局域网地址、当前地址、上次对话；SharedPreferences 持久化
│   └── AgyEndpoints.kt      服务端路径常量
├── router/NetworkRouter.kt  测速选线、同步局域网地址、一次性 token 交接
├── push/
│   ├── PushManager.kt               FCM token、上报、通知深链、清角标
│   ├── AgyFirebaseMessagingService.kt
│   └── AgentStatusNotifier.kt       Agent 状态通知（对照 iOS 实时活动）
├── web/
│   ├── MainActivity.kt      边到边全屏 WebView 主界面
│   ├── WebShell.kt          WebView 封装
│   └── NativeBridge.kt      window.__agyNativeApp 桥
└── ui/                      Onboarding / 设置 / 扫码（纯 View）
```

## 约定

- 代码里的 `TODO(router)` / `TODO(push)` / `TODO(webshell)` / `TODO(ui)` 标明各模块负责人要补的地方。
- `AppViewModel` 不持有 View：通过 `webCommands`（`WebCommand`）驱动 `MainActivity` 里的 `WebShell`。
- 网页桥对象名固定为 `window.__agyNativeApp`，方法与 iOS 一致；状态字段沿用 `apnsEnabled/apnsReady/apnsHint`（`internal/powertools/files/client.js` 依赖这几个 key）。
- 新增依赖前请先在看板说明，避免并行修改 `app/build.gradle.kts` 冲突。
