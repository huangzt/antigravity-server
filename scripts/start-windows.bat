@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

title Antigravity Server

echo.
echo   Antigravity Server — Windows 一键启动
echo.

set "SCRIPT_DIR=%~dp0"
set "BIN="

if exist "%SCRIPT_DIR%agy-server.exe" (
    set "BIN=%SCRIPT_DIR%agy-server.exe"
) else if exist "%SCRIPT_DIR%..\agy-server.exe" (
    set "BIN=%SCRIPT_DIR%..\agy-server.exe"
) else (
    for /f "delims=" %%I in ('where agy-server.exe 2^>nul') do (
        if not defined BIN set "BIN=%%I"
    )
)

if not defined BIN (
    echo   [错误] 未找到 agy-server.exe。
    echo   请确认本脚本与 agy-server.exe 放在同一个解压目录中。
    echo.
    pause
    exit /b 1
)

:: 尝试解除 Windows 下载标记，减少安全弹窗
powershell -NoProfile -ExecutionPolicy Bypass -Command "Unblock-File -Path '%BIN%' -ErrorAction SilentlyContinue" >nul 2>&1
echo   [OK] 已找到程序：%BIN%

:: 检查 Antigravity 桌面端是否已运行
set "DAEMON_DIR=%USERPROFILE%\.gemini\antigravity\daemon"
dir /b "%DAEMON_DIR%\*.json" >nul 2>&1
if %errorlevel%==0 (
    echo   [OK] 已检测到正在运行的 Antigravity 桌面应用
) else (
    echo   [提示] 暂未检测到运行中的 Antigravity 桌面应用。
    echo          请先打开电脑上的 Antigravity 桌面端并登录，再按任意键继续...
    pause >nul
)

:: 检查 Powertools 插件（可选）
set "PT_DIR=%USERPROFILE%\.gemini\config\plugins\agy-powertools"
if exist "%PT_DIR%" (
    echo   [OK] 已检测到 Powertools 插件，启动后将自动联动（多账号额度/汉化/切号）
) else (
    echo   [提示] 未检测到 Powertools 插件，不影响正常使用；安装后重启即可自动生效。
)

:: 检查 Tailscale（可选）
where tailscale >nul 2>&1
if %errorlevel%==0 (
    for /f "delims=" %%T in ('tailscale ip -4 2^>nul') do (
        if not defined TS_IP set "TS_IP=%%T"
    )
    if defined TS_IP (
        echo   [OK] 检测到 Tailscale：手机装好 Tailscale 后可直接访问 http://!TS_IP!:8765
        echo        进阶：如需免费 HTTPS 与锁屏推送，可另开终端运行一次：tailscale serve --bg 8765
    )
) else (
    echo   [提示] 无公网域名时，电脑和手机各装一个免费 Tailscale 即可在外面用手机直连本机。
)

echo.
echo   提示：首次运行如弹出 Windows 防火墙窗口，请勾选「专用网络」并点击「允许访问」。
echo   正在启动 agy-server（首次运行会提示设置访问密码，关闭本窗口或按 Ctrl+C 停止）...
echo.

"%BIN%" %*
set "EXIT_CODE=%errorlevel%"
echo.
if not "%EXIT_CODE%"=="0" (
    echo   [退出] agy-server 已停止（退出码：%EXIT_CODE%）。
)
pause
exit /b %EXIT_CODE%
