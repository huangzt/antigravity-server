# Antigravity Mobile (Native iOS Companion App)

Lightweight, zero-dependency SwiftUI + `WKWebView` iOS companion app for `antigravity-server` (iOS 16.0+).

Built for Apple Developer account holders who want the ultimate iPhone experience beyond Safari PWA:

- **Zero browser chrome**: True edge-to-edge native fullscreen on both Public HTTPS domains and HTTP LAN IPs (no Safari address bar or bottom toolbar).
- **Automatic LAN ↔ Public Domain routing**: Races your Mac's Wi-Fi/Ethernet LAN IP (0.6s) against your Public Domain on launch & foreground, auto-syncs live LAN IPs from `/__agy/api/powertools/network`, and switches password-free via single-use handoff tokens without losing the current `/c/<id>` conversation.
- **Native APNs lock-screen push (HTTP/2 `.p8`)**: Pure-Go backend APNs sender works across both LAN and Public routes, auto-routes Xcode Debug (`sandbox`) and Release/TestFlight (`production`) tokens, clears badge on foreground, and deep-links straight into `/c/<conversationId>` on tap.
- **Native clipboard & haptics**: `window.__agyNativeApp.copyText` writes directly to `UIPasteboard` with haptic feedback — works seamlessly even over HTTP LAN IPs.

---

## 2 分钟上手（中文）

### 第 1 步：在 Mac 端配置 APNs `.p8` 推送密钥

在 `~/.agy-remote/apns.json` 创建配置文件（**切勿提交到 Git**）：

```json
{
  "keyPath": "~/Desktop/AuthKey_XXXXXXXXXX.p8",
  "keyId": "你的10位KeyID",
  "teamId": "你的10位AppleTeamID",
  "bundleId": "com.yourname.antigravity.mobile"
}
```

> - `keyId`：即 `.p8` 文件名 `AuthKey_<KeyID>.p8` 中的 10 位字母数字。
> - `teamId`：在 [Apple Developer Membership](https://developer.apple.com/account#MembershipDetailsCard) 页面可查到。
> - `bundleId`：需与第 2 步 Xcode 里设置的 **Bundle Identifier** 完全一致。
> - 配置完后重启 `./agy-server` 即可自动加载（也可以通过环境变量 `AGY_APNS_KEY_PATH` / `AGY_APNS_KEY_ID` / `AGY_APNS_TEAM_ID` / `AGY_APNS_BUNDLE_ID` 配置）。

### 第 2 步：在 Xcode 编译安装到 iPhone

1. 打开工程：
   ```bash
   open ios-app/AntigravityMobile.xcodeproj
   ```
   *(若修改了 `project.yml`，可运行 `cd ios-app && xcodegen generate` 重新生成工程)*
2. 在 Xcode 左侧选中项目 **AntigravityMobile → TARGETS → AntigravityMobile → Signing & Capabilities**：
   - **Team**：选择你的 Apple 开发者账号
   - **Bundle Identifier**：改成与 `~/.agy-remote/apns.json` 中 `bundleId` 一致的唯一 ID（例如 `com.yourname.antigravity.mobile`）
   - 确认下方已自动包含 **Push Notifications** 能力
3. 顶部设备栏选择你的 iPhone，按 `⌘ + R` 安装运行。
4. 首次打开填入你的公网域名（局域网地址可选填，登录成功后会自动从 Mac 同步），允许通知权限即可！

> 随时可以点击页面右上角 **`✨` → 设置 → App 网络与推送设置** 打开原生路由测速、管理公网/局域网地址或发送测试推送。

---

## Quick Start (English)

1. Create `~/.agy-remote/apns.json` on the host running `agy-server` (never commit `.p8` keys):
   ```json
   {
     "keyPath": "/path/to/AuthKey_XXXXXXXXXX.p8",
     "keyId": "YOUR_KEY_ID",
     "teamId": "YOUR_TEAM_ID",
     "bundleId": "com.yourname.antigravity.mobile"
   }
   ```
   Restart `agy-server`. Both Xcode Debug (sandbox) and Release/TestFlight (production) device tokens are handled automatically.
2. Open `ios-app/AntigravityMobile.xcodeproj` in Xcode → **Signing & Capabilities** → select your **Team** and set **Bundle Identifier** to match `bundleId`.
3. Connect your iPhone and press **Run (`⌘R`)**. Enter your public URL on first launch; LAN IPs are auto-synced from your Mac and seamlessly preferred whenever reachable.
