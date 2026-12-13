$ErrorActionPreference = "Stop"
$version = [regex]::Match((Get-Content mygo.config.ts -Raw), '(?m)^  version: "([0-9.]+)"').Groups[1].Value
if (!$version) { throw "App version missing" }
$dir = "build/windows-amd64"
Add-Type -AssemblyName System.Drawing
$icons = foreach ($file in @("$dir/云上资料库.exe", "$dir/yszhp-setup-$version-amd64.exe")) {
  $item = Get-Item -LiteralPath $file
  $metadata = $item.VersionInfo
  if ($metadata.ProductName -ne "云上资料库" -or $metadata.ProductVersion -ne $version -or $metadata.FileVersion -ne $version) {
    throw "Unexpected product name or version in $file"
  }
  $icon = [System.Drawing.Icon]::ExtractAssociatedIcon($item.FullName)
  if (!$icon) { throw "Icon missing from $file" }
  $bitmap = $icon.ToBitmap()
  $stream = [IO.MemoryStream]::new()
  $bitmap.Save($stream, [System.Drawing.Imaging.ImageFormat]::Png)
  [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($stream.ToArray()))
  $stream.Dispose()
  $bitmap.Dispose()
  $icon.Dispose()
}
if ($icons[0] -ne $icons[1]) { throw "Installer and application icons differ" }
Write-Host "Verified 云上资料库 $version and matching icons"
