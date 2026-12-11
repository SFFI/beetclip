# Build BeetClip (Windows): GUI subsystem, stripped, smaller binaries.
# Usage:  .\build.ps1
#         .\build.ps1 -Clean
param(
    [switch]$Clean
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$ld = "-H=windowsgui -s -w"
$outMain = "build\beetclip.exe"
$plugOut = "plugins\bin"
$copyTo  = "build\plugins\bin"

if ($Clean) {
    Remove-Item -Recurse -Force build, $plugOut -ErrorAction SilentlyContinue
}

New-Item -ItemType Directory -Force -Path (Split-Path $outMain), $plugOut | Out-Null

Write-Host "==> beetclip.exe"
go build -trimpath "-ldflags=$ld" -o $outMain .

$plugins = @("mock", "meilisearch", "elasticsearch", "redis", "memcached")
foreach ($p in $plugins) {
    Write-Host "==> $p.exe"
    go build -trimpath "-ldflags=$ld" -o (Join-Path $plugOut "$p.exe") "./plugins/search/$p"
}

New-Item -ItemType Directory -Force -Path $copyTo | Out-Null
Copy-Item (Join-Path $plugOut "*.exe") $copyTo -Force

Write-Host ""
Write-Host "Artifacts:"
Get-ChildItem $outMain, (Join-Path $plugOut "*.exe") | ForEach-Object {
    "{0,10:N2} MB  {1}" -f ($_.Length / 1MB), $_.FullName
}
