$ErrorActionPreference = 'Stop'
# Windows Release 构建：从同目录 .mirror-app-key（32 位 hex，镜像节点上的 App 密钥）
# 读密钥并以 --dart-define 注入，密钥不进源码、不进 git。
$keyFile = Join-Path $PSScriptRoot '.mirror-app-key'
if (-not (Test-Path $keyFile)) {
  throw "missing .mirror-app-key in $PSScriptRoot (copy it from a mirror node: /root/yszhp-sync/.app-key)"
}
$key = (Get-Content $keyFile -Raw).Trim()
if ($key.Length -ne 32) {
  throw ".mirror-app-key must be 32 hex chars, got $($key.Length)"
}
Set-Location $PSScriptRoot
flutter build windows --release --dart-define="MIRROR_APP_KEY=$key"
