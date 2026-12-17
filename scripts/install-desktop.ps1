#Requires -Version 5.1
[CmdletBinding()]
param(
    [string]$Dir = "$env:LOCALAPPDATA\Programs\agy-server",
    [switch]$NoStart
)

$ErrorActionPreference = 'Stop'
$repo = 'huangzt/antigravity-server'

function Write-Step($message) { Write-Host "  $([char]0x2713) $message" -ForegroundColor Green }
function Write-Info($message) { Write-Host "  $message" }
function Write-Fail($message) {
    Write-Host ""
    Write-Host "  $([char]0x2715) $message" -ForegroundColor Red
    Write-Host ""
    exit 1
}

Write-Host ""
Write-Host "  Antigravity Server (Enhanced Fork)" -ForegroundColor White
Write-Host "  Desktop Companion restored for Antigravity 2.34+ / 2.36+." -ForegroundColor DarkGray
Write-Host ""

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { Write-Fail "Unsupported architecture: $env:PROCESSOR_ARCHITECTURE" }
}

$url = if ($env:AGY_BINARY_URL) {
    $env:AGY_BINARY_URL
} else {
    "https://github.com/$repo/releases/latest/download/agy-server_windows_$arch.zip"
}

$work = Join-Path ([System.IO.Path]::GetTempPath()) ("agy-server-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work -Force | Out-Null

try {
    Write-Info "Downloading for windows/$arch..."
    $archive = Join-Path $work 'agy-server.zip'
    Invoke-WebRequest -Uri $url -OutFile $archive -UseBasicParsing

    Expand-Archive -Path $archive -DestinationPath $work -Force
    $binary = Join-Path $work 'agy-server.exe'
    if (-not (Test-Path $binary)) { Write-Fail 'The archive did not contain agy-server.exe.' }

    New-Item -ItemType Directory -Path $Dir -Force | Out-Null
    $installed = Join-Path $Dir 'agy-server.exe'
    Copy-Item -Path $binary -Destination $installed -Force
    Unblock-File -Path $installed
    Write-Step "Installed $installed"

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if ($userPath -notlike "*$Dir*") {
        [Environment]::SetEnvironmentVariable('Path', "$userPath;$Dir", 'User')
        Write-Step 'Added it to your PATH (restart your terminal to use "agy-server")'
    }

    $startBat = Join-Path $work 'start-windows.bat'
    if (Test-Path $startBat) {
        Copy-Item -Path $startBat -Destination (Join-Path $Dir 'start-windows.bat') -Force
        Unblock-File -Path (Join-Path $Dir 'start-windows.bat') -ErrorAction SilentlyContinue
    }

    Write-Host ""
    Write-Info 'Keep Antigravity Desktop open, then run "agy-server" (or double-click start-windows.bat).'
    Write-Host "  Docs: https://github.com/$repo/blob/main/docs/quick-start-zh.md" -ForegroundColor DarkGray
    Write-Host ""
} finally {
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
