#!/usr/bin/env bash
set -euo pipefail

# Antigravity Server — macOS 一键启动脚本（桌面伴侣模式）
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

BOLD=$'\033[1m'
DIM=$'\033[90m'
GREEN=$'\033[32m'
YELLOW=$'\033[33m'
RED=$'\033[31m'
CYAN=$'\033[36m'
OFF=$'\033[0m'

say()  { printf '  %s\n' "$*"; }
ok()   { printf '  %s✓%s %s\n' "$GREEN" "$OFF" "$*"; }
warn() { printf '  %s!%s %s\n' "$YELLOW" "$OFF" "$*"; }
die()  { printf '\n  %s✕%s %s\n\n' "$RED" "$OFF" "$*" >&2; exit 1; }

find_binary() {
  if [ -x "$SCRIPT_DIR/agy-server" ]; then
    printf '%s' "$SCRIPT_DIR/agy-server"
  elif [ -f "$SCRIPT_DIR/agy-server" ]; then
    chmod +x "$SCRIPT_DIR/agy-server"
    printf '%s' "$SCRIPT_DIR/agy-server"
  elif [ -x "$SCRIPT_DIR/../agy-server" ]; then
    printf '%s' "$SCRIPT_DIR/../agy-server"
  elif command -v agy-server >/dev/null 2>&1; then
    command -v agy-server
  else
    return 1
  fi
}

printf '\n  %sAntigravity Server — macOS 一键启动%s\n\n' "$BOLD" "$OFF"

BIN="$(find_binary)" || die "未找到 agy-server 可执行文件。请确认本脚本与 agy-server 在同一目录，或先运行安装脚本。"

# 解除 macOS 手动下载压缩包后的隔离属性，避免弹出“无法验证开发者”
if [ "$(uname -s)" = "Darwin" ]; then
  xattr -d com.apple.quarantine "$BIN" 2>/dev/null || true
fi
ok "已就绪：$BIN"

# 检查 Antigravity 桌面端是否正在运行
DAEMON_DIR="${ANTIGRAVITY_APP_DATA_DIR:-$HOME/.gemini/antigravity}/daemon"
has_daemon() {
  compgen -G "$DAEMON_DIR/*.json" >/dev/null 2>&1
}

if has_daemon; then
  ok "已检测到正在运行的 Antigravity 桌面应用"
else
  warn "暂未检测到运行中的 Antigravity 桌面应用（$DAEMON_DIR）"
  say "  请先打开电脑上的 Antigravity 桌面端并完成登录。"
  if [ -t 0 ]; then
    printf '  打开桌面端后按回车继续（或按 Ctrl+C 退出）...'
    read -r _
  fi
fi

# 检查 Powertools 插件是否已安装（可选）
PT_DIR="${AGY_POWERTOOLS_DIR:-$HOME/.gemini/config/plugins/agy-powertools}"
if [ -d "$PT_DIR" ]; then
  ok "已检测到 Powertools 插件，启动后将自动联动（多账号额度/汉化/切号）"
else
  say "${DIM}提示：未检测到 Powertools 插件，不影响正常使用；如需多账号额度与切号，在桌面端安装 agy-powertools 后重启即可自动生效。${OFF}"
fi

# 检查 Tailscale（可选，无域名外网直连）
if command -v tailscale >/dev/null 2>&1; then
  TS_IP="$(tailscale ip -4 2>/dev/null | head -n 1 || true)"
  if [ -n "$TS_IP" ]; then
    ok "检测到 Tailscale：手机安装 Tailscale 后可直接访问 ${CYAN}http://${TS_IP}:8765${OFF}"
    say "${DIM}  进阶：如需免费 HTTPS 与锁屏推送，可另开终端执行一次：tailscale serve --bg 8765${OFF}"
  fi
else
  say "${DIM}提示：出门在外想用手机直连本机，电脑和手机各装一个免费的 Tailscale 即可（无需域名）。${OFF}"
fi

printf '\n  %s正在启动 agy-server（首次运行会提示设置访问密码，按 Ctrl+C 可停止）...%s\n\n' "$BOLD" "$OFF"
exec "$BIN" "$@"
