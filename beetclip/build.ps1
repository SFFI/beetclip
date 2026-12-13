# Build BeetClip for Windows.
# Production path uses `go tool mygo build` so the SQLite native module is linked.
# Usage:  .\build.ps1
#         .\build.ps1 -Clean
param(
    [switch]$Clean,
    [switch]$NoUPX
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$ld = "-H=windowsgui -s -w"
$plugOut = "plugins\bin"
# mygo output directory (see mygo.json "out": "build")
$mygoOut = "build\windows-amd64"
$mainExe = Join-Path $mygoOut "BeetClip.exe"

function Find-UPX {
    $candidates = @(
        (Join-Path $env:TEMP "upx\upx-4.2.4-win64\upx.exe"),
        (Join-Path $env:LOCALAPPDATA "upx\upx.exe"),
        "upx.exe"
    )
    foreach ($c in $candidates) {
        if ($c -eq "upx.exe") {
            $cmd = Get-Command upx -ErrorAction SilentlyContinue
            if ($cmd) { return $cmd.Source }
        } elseif (Test-Path $c) { return $c }
    }
    return $null
}

function Invoke-UPX([string]$path) {
    if ($NoUPX) { return }
    $upx = Find-UPX
    if (-not $upx) { Write-Host "  (UPX not found — skip compress)"; return }
    # --lzma: better ratio than default NRV (~31% vs ~37% of original)
    & $upx --lzma -9 -q --force $path 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) {
        & $upx -9 -q --force $path 2>$null | Out-Null
    }
}

if ($Clean) {
    Remove-Item -Recurse -Force build, $plugOut -ErrorAction SilentlyContinue
}

Write-Host "==> mygo build (includes Sqlitecore native module + signed update archive)"
# Order matters for signatures:
#   1) mygo build signs update-windows-amd64.json and beetclip-*-windows-amd64.tar.gz
#   2) UPX compresses only the runnable exe/DLL for local size — never rewrites the signed tar
# Signed hot-update builds: MYGO_UPDATER_PRIVATE_KEY or %AppData%\mygo\update-keys\mygo-update.key
if (-not $env:MYGO_UPDATER_PRIVATE_KEY) {
    $keyPath = Join-Path $env:APPDATA "mygo\update-keys\mygo-update.key"
    if (Test-Path $keyPath) {
        $env:MYGO_UPDATER_PRIVATE_KEY = Get-Content -Raw $keyPath
        Write-Host "  loaded updater key from $keyPath"
    } else {
        Write-Host "  ! MYGO_UPDATER_PRIVATE_KEY not set — update manifests will NOT be written"
    }
}
go tool mygo build -skip-installer
if ($LASTEXITCODE -ne 0) { throw "mygo build failed" }

Write-Host "==> UPX compress runnable binaries (after signing; signed tar untouched)"
Invoke-UPX $mainExe
Invoke-UPX (Join-Path $mygoOut "Sqlitecore.dll")

# Optional: strip again is already handled inside mygo/go; ensure GUI subsystem is set by mygo.
Write-Host "==> plugins"
New-Item -ItemType Directory -Force -Path $plugOut | Out-Null
$plugins = @("meilisearch", "redis")
foreach ($p in $plugins) {
    go build -trimpath "-ldflags=$ld" -o (Join-Path $plugOut "$p.exe") "./plugins/search/$p"
    if ($LASTEXITCODE -ne 0) { throw "plugin $p failed" }
    Invoke-UPX (Join-Path $plugOut "$p.exe")
}

# Ship plugins next to the main executable
$ship = Join-Path $mygoOut "plugins\bin"
New-Item -ItemType Directory -Force -Path $ship | Out-Null
Copy-Item (Join-Path $plugOut "*.exe") $ship -Force

# Ship locale JSON next to the exe for dynamic reload (no rebuild needed)
$locShip = Join-Path $mygoOut "locales"
New-Item -ItemType Directory -Force -Path $locShip | Out-Null
Copy-Item "locales\*.json" $locShip -Force
New-Item -ItemType Directory -Force -Path "build\locales" | Out-Null
Copy-Item "locales\*.json" "build\locales" -Force

# Optional config.yaml template next to the exe
if (Test-Path "config.yaml") {
    Copy-Item "config.yaml" (Join-Path $mygoOut "config.yaml") -Force
    Copy-Item "config.yaml" "build\config.yaml" -Force
}

# Convenience copy at build\beetclip.exe — must include Sqlitecore.dll next to it
Copy-Item $mainExe "build\beetclip.exe" -Force
Copy-Item (Join-Path $mygoOut "Sqlitecore.dll") "build\" -Force -ErrorAction SilentlyContinue
Copy-Item (Join-Path $mygoOut "icon.png") "build\" -Force -ErrorAction SilentlyContinue

Write-Host ""
Write-Host "Artifacts:"
Get-ChildItem $mainExe, "build\beetclip.exe", (Join-Path $plugOut "*.exe") -ErrorAction SilentlyContinue |
    ForEach-Object { "{0,10:N2} MB  {1}" -f ($_.Length / 1MB), $_.FullName }

Write-Host ""
Write-Host "Run: $mainExe"
