# Antigravity Mobile（原生 Android 壳）

`antigravity-server` 的 Android 原生壳：Kotlin + 系统 WebView，功能完整对齐 `ios-app/`（边到边全屏无浏览器栏、局域网 ↔ 公网自动测速选线与一次性免密交接、FCM 锁屏推送与深链、通知栏实时状态卡片、原生剪贴板与触感反馈、扫码自动登录与文件/拍照上传）。

- 包名 `com.antigravity.mobile`，`minSdk 26`（Android 8.0+），`targetSdk 36`，`compileSdk 36.1`（Android 16 QPR2）
- AGP 9.3.1 / Kotlin 2.2.10 / Gradle 9.7.1（wrapper），JDK 17
- UI：纯 Android View（`ComponentActivity` + 平台 `Theme.Material`），零重型框架依赖（无 Compose / AppCompat / Material Components）

## 2 分钟上手

### 第 1 步：编译安装到手机

前置：JDK 17、Android SDK（需装 `platforms;android-36.1` 与 `build-tools;36.1.0`）。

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

### 第 2 步：首次连接

打开 App 后选择「扫描电脑端二维码（推荐）」，对准 `agy-server` 页面上的二维码即可自动保存地址并免密登录；也可以手动填写公网地址与可选的局域网地址。

> 随时可从网页右上角 **✨ → 设置 → App 网络与推送设置** 打开原生设置页，进行重新测速、切换线路、管理地址、测试推送与实时状态通知。

### 第 3 步：开启原生 FCM 推送（可选）

1. **Android 端**：把 Firebase 控制台下载的 `google-services.json` 放到 `android-app/app/`（或 `app/src/debug/`、`app/src/release/`），构建时会自动启用 `com.google.gms.google-services` 插件。**没有这个文件也能正常编译运行**，此时 `BuildConfig.HAS_FIREBASE_CONFIG = false`，推送功能自动降级不崩溃。`google-services.json` 已被 `.gitignore` 忽略，切勿提交。
2. **Mac 服务端**：按 [docs/android-fcm-push.md](../docs/android-fcm-push.md) 在 `~/.agy-remote/fcm.json`（或 `AGY_FCM_*` 环境变量）配置 Firebase 服务账号后重启 `agy-server`。

## 运行测试与检查

```bash
cd android-app
./gradlew assembleDebug testDebugUnitTest lint
```

## 目录结构

```
app/src/main/java/com/antigravity/mobile/
├── AntigravityApp.kt        应用入口（初始化推送与状态监听）
├── AppViewModel.kt          进程级状态中心与线路/推送编排
├── model/
│   ├── ServerConfig.kt      公网/局域网地址、安全明文校验、SharedPreferences 持久化
│   └── AgyEndpoints.kt      服务端接口路径常量
├── router/
│   └── NetworkRouter.kt     并发测速选线、局域网地址同步、一次性 token 免密交接
├── push/
│   ├── PushManager.kt               FCM token、服务端登记/注销、通知提醒、深链与清角标
│   ├── AgyFirebaseMessagingService.kt
│   ├── AgentStatusNotifier.kt       通知栏实时状态卡片（Android 16 自动升级 Live Update）
│   ├── PushPayload.kt               FCM data payload 解析
│   ├── AgentStatusContent.kt        状态到通知内容的映射
│   ├── ActiveSnapshotParser.kt      服务端活动快照解析
│   └── PushHttp.kt                  原生推送 HTTP 客户端（拒绝公网明文）
├── web/
│   ├── MainActivity.kt      全屏 WebView 主界面、安全区/键盘适配、文件上传、媒体与通知权限
│   ├── WebShell.kt          WebView 封装（SPA 原地跳转、自动登录、外链分流、崩溃恢复）
│   ├── NativeBridge.kt      window.__agyNativeApp 桥（受限 origin 白名单）
│   └── WebPolicy.kt         导航策略、origin 白名单、明文拦截与脚本构造纯函数
└── ui/
    ├── OnboardingActivity.kt 首次引导与扫码/手动配置
    ├── SettingsActivity.kt   网络测速、地址管理、推送与状态通知设置
    ├── QrScanActivity.kt     相机二维码扫描（支持手电筒与权限引导）
    └── ViewExt.kt            深浅色纯 View 组件工具
```
