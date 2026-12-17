# Antigravity Server 中文快速上手指南（Mac / Windows，无需域名）

这份指南面向**不想折腾服务器和域名、下载就能用手机连自己电脑 Antigravity** 的用户。

> 核心前提：**保持你电脑上的 Antigravity 桌面应用处于打开状态**，然后运行 `agy-server` 即可，不用关闭桌面端，也不会影响桌面端正常使用。

---

## 一、下载与一键运行

前往 [GitHub Releases](https://github.com/huangzt/antigravity-server/releases/latest) 下载对应系统的压缩包并解压：

| 你的电脑 | 下载哪个文件 |
| :--- | :--- |
| **Mac（M1 / M2 / M3 / M4 芯片）** | `agy-server_darwin_arm64.tar.gz` |
| **Mac（老款 Intel 芯片）** | `agy-server_darwin_amd64.tar.gz` |
| **Windows（常见 64 位电脑）** | `agy-server_windows_amd64.zip` |
| **Windows（ARM 电脑）** | `agy-server_windows_arm64.zip` |

### Mac 运行方式

1. 打开电脑上的 **Antigravity 桌面端**；
2. 解压下载的压缩包，在终端进入解压目录执行：
   ```bash
   ./start-mac.sh
   ```
   > 脚本会自动解除 macOS 的“无法验证开发者”拦截并启动服务；如果也可以选择一行命令安装到系统目录：
   > ```bash
   > curl -fsSL https://raw.githubusercontent.com/huangzt/antigravity-server/main/scripts/install-desktop.sh | bash
   > agy-server
   > ```
3. **首次运行**会提示你设置一个访问密码（至少 8 位），设置完成后终端会打印出本机访问地址和二维码。

### Windows 运行方式

1. 打开电脑上的 **Antigravity 桌面端**；
2. 解压下载的 `agy-server_windows_amd64.zip`，**双击里面的 `start-windows.bat`**；
   - 如果 Windows 弹出「Windows 已保护你的电脑」，点 **更多信息 → 仍要运行**；
   - 如果弹出 **Windows 防火墙** 提示，勾选「专用网络」并点 **允许访问**（否则手机连不上 8765 端口）；
3. **首次运行**按提示设置一个访问密码（至少 8 位），完成后即可看到访问地址和二维码。

---

## 二、没有域名，出门怎么用手机连？（Tailscale 免费方案）

- **在同一个 Wi-Fi 下**：直接用终端打印出的局域网地址（例如 `http://192.168.x.x:8765`）即可。
- **出门在外 / 5G 下想连公司或家里的电脑**：推荐使用免费的 **[Tailscale](https://tailscale.com/download)**（无需公网 IP、无需域名、无需配置路由器）：

### 方式 1：最简直连（2 分钟搞定）
1. 在**电脑**和**手机**上分别安装 Tailscale，并用**同一个账号**登录；
2. 电脑运行 `start-mac.sh` / `start-windows.bat`，终端会自动识别出你的 Tailscale IP（形如 `100.x.y.z`）；
3. 手机直接访问 `http://100.x.y.z:8765`（或在手机 App 里扫码），即可随时随地加密直连自己的电脑。

### 方式 2：免费 HTTPS + 免费锁屏推送（推荐！）
如果你希望手机浏览器安装到主屏幕后能收到 **Web Push 锁屏通知**（不需要苹果开发者账号，也不需要 Google Firebase）：
1. 登录 [Tailscale 管理后台 DNS 页面](https://login.tailscale.com/admin/dns)，打开 **MagicDNS** 和 **HTTPS Certificates**；
2. 在你的电脑终端执行一次：
   ```bash
   tailscale serve --bg 8765
   ```
3. 命令会输出一个专属加密域名（如 `https://my-mac.tailxxxx.ts.net`）。之后在手机上直接用这个 `https://` 地址打开并「添加到主屏幕」，点右上角 **`✨` 增强中心** 即可一键开启锁屏推送。

---

## 三、手机端怎么打开？（推荐 PWA，免装 App 也能全屏与锁屏推送）

**不需要安装 iOS 原生壳，也不需要苹果开发者账号 / 签名**，`agy-server` 原生完整支持手机 PWA（添加到主屏幕）：

### iPhone（Safari PWA，推荐）
1. 用 **Safari** 打开你的服务地址（推荐用上面 Tailscale 方式 2 的 `https://xxx.ts.net`）；
2. 点底部分享按钮 **`⎋`** → 选择 **「添加到主屏幕」**；
3. **从主屏幕桌面图标打开**，即享独立全屏窗口（无浏览器地址栏）；
4. 点右上角 **`✨` 增强中心**，即可一键开启 **免费 Web Push 锁屏推送**（点锁屏通知直达对应会话）。

> **iPhone 开启 PWA 锁屏推送的 3 个前提（苹果系统要求）**：
> 1. 系统版本 **iOS 16.4 及以上**；
> 2. 通过**正规 HTTPS 地址**访问（如 `tailscale serve` 提供的 `https://xxx.ts.net`）；
> 3. **必须先「添加到主屏幕」并从桌面图标打开**（直接在 Safari 网页里打开时，苹果系统不允许订阅推送）。
>
> *注：如果仅使用 `http://100.x.y.z:8765`，同样可以添加到主屏幕全屏对话，只是无法开启 Web Push 锁屏通知。*

### 安卓手机（二选一）
- **方式 A（推荐：原生壳通用 APK）**：在 [GitHub Releases](https://github.com/huangzt/antigravity-server/releases/latest) 直接下载 **`antigravity-android-universal-*.apk`** 安装，扫码即可连，支持全屏无地址栏、局域网/外网自动测速切换、原生扫码与系统剪贴板；
- **方式 B（Chrome PWA）**：用 Chrome 打开你的 `https://` 地址 → 右上角菜单 **`⋮`** → **「安装应用 / 添加到主屏幕」**，同样支持独立全屏与免费 Web Push 锁屏通知。

> **关于推送说明**：
> - 没配置任何推送**完全不影响**聊天、审批、文件上传、多账号切换等全部核心功能；
> - 通用版安卓 APK 不包含任何人的私人 Firebase 密钥（安全、零隐私风险）；
> - 如果需要免费锁屏通知，最省事的方法是按上面「Tailscale 方式 2」开启 HTTPS PWA Web Push；如果安卓用户希望自建专属 FCM 原生推送，可参考 [docs/android-fcm-push.md](docs/android-fcm-push.md)。

---

## 四、安装 Powertools 插件（可选，装了自动生效）

`agy-server` **不装 Powertools 也能正常使用**；但如果你在电脑的 Antigravity 桌面端安装了 `agy-powertools` 插件，重启 `agy-server` 后会自动识别并联动，**不需要改任何配置文件**：

- **自动解锁的能力**：
  - 完整 12 国语言汉化；
  - 精确上下文窗口用量与缓存命中率明细；
  - 多账号 5 小时 / 周额度总览与一键远程安全切号。
- **安装位置（插件市场安装后会自动落在这里）**：
  - Mac：`~/.gemini/config/plugins/agy-powertools`
  - Windows：`%USERPROFILE%\.gemini\config\plugins\agy-powertools`
- **小提示**：手机端使用「刷新多账号额度 / 远程切号」时，服务端会调用电脑上的 `node`，因此需要电脑已安装 [Node.js](https://nodejs.org/)（常见开发机一般已装）。

---

## 五、常见问题速查

| 现象 | 解决方法 |
| :--- | :--- |
| Mac 提示“无法打开，因为无法验证开发者” | 使用压缩包里的 `./start-mac.sh` 启动，或手动执行 `xattr -d com.apple.quarantine ./agy-server` |
| 手机连不上 Windows 电脑的 `8765` 端口 | 在 Windows 防火墙中允许 `agy-server.exe` 通过（专用网络 / 公共网络按需勾选） |
| 忘记访问密码 | 在终端运行 `agy-server passwd`（或 `agy-server.exe passwd`）重新设置密码 |
| 提示找不到 Antigravity 桌面端 | 先打开并登录电脑上的 Antigravity 桌面应用，再重启 `agy-server` |
| 电脑合盖 / 休眠后手机连不上 | 桌面伴侣模式依赖电脑保持开机联网；如需 24 小时在线，建议关闭合盖休眠或用 Linux 服务器模式 |
