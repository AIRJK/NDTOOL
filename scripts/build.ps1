param([switch]$SkipTests)
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
Push-Location $projectRoot
try {
  if (-not (Test-Path '.build-tools/wails3.exe')) {
    $previousGoBin = $env:GOBIN
    try { $env:GOBIN = Join-Path $projectRoot '.build-tools'; go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0; if ($LASTEXITCODE) { throw 'Wails 工具安装失败' } }
    finally { $env:GOBIN = $previousGoBin }
  }
  & ./.build-tools/wails3.exe generate bindings -ts
  if ($LASTEXITCODE) { throw '服务绑定生成失败' }
  Push-Location frontend
  try { npm ci; if ($LASTEXITCODE) { throw '前端依赖安装失败' }; npm run build; if ($LASTEXITCODE) { throw '前端构建失败' } }
  finally { Pop-Location }
  if (-not $SkipTests) { go test ./...; if ($LASTEXITCODE) { throw 'Go 测试失败' } }
  & ./.build-tools/wails3.exe generate syso -arch amd64 -icon build/appicon.ico -info build/windows/info.json -manifest build/windows/ndtool.manifest -out ndtool_windows_amd64.syso
  if ($LASTEXITCODE) { throw 'Windows 资源生成失败' }
  $releaseDir = Join-Path $projectRoot 'dist/NDTOOL'
  New-Item -ItemType Directory -Force -Path $releaseDir, "$releaseDir/tools", "$releaseDir/output", "$releaseDir/logs", "$releaseDir/licenses" | Out-Null
  try {
    go build -trimpath -tags production -ldflags '-s -w -H=windowsgui' -o "$releaseDir/NDTOOL.exe" .
    if ($LASTEXITCODE) { throw '程序构建失败' }
  } finally { if (Test-Path -LiteralPath 'ndtool_windows_amd64.syso') { Remove-Item -LiteralPath 'ndtool_windows_amd64.syso' } }
  foreach ($tool in @('ffmpeg.exe','ffprobe.exe')) { if (-not (Test-Path "tools/$tool")) { throw "缺少 tools/$tool" }; Copy-Item -LiteralPath "tools/$tool" -Destination "$releaseDir/tools/$tool" }
  Copy-Item -LiteralPath NDTOOL.png -Destination $releaseDir
  Copy-Item -Path licenses/* -Destination "$releaseDir/licenses" -Recurse -Force
  if (-not (Test-Path "$releaseDir/config.json")) { Copy-Item -LiteralPath build/config.default.json -Destination "$releaseDir/config.json" }
  if (Test-Path README.md) { Copy-Item -LiteralPath README.md -Destination "$releaseDir/使用说明.md" }
  Write-Output "构建完成：$releaseDir/NDTOOL.exe"
} finally { Pop-Location }
