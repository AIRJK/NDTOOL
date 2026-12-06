param([string]$Version = '1.0.0')
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
$releaseDir = Join-Path $projectRoot 'dist/NDTOOL'
$zipPath = Join-Path $projectRoot "dist/NDTOOL-$Version-windows-x64.zip"
if (-not (Test-Path -LiteralPath "$releaseDir/NDTOOL.exe")) { throw '请先运行 scripts/build.ps1' }
$packageItems = @('NDTOOL.exe','NDTOOL.png','config.json','tools','output','logs','licenses','使用说明.md')
$unexpected = Get-ChildItem -LiteralPath $releaseDir -Force | Where-Object { $_.Name -notin $packageItems }
if ($unexpected) { throw "发布目录包含非交付文件：$($unexpected.Name -join ', ')" }
$usedOutput = Get-ChildItem -LiteralPath "$releaseDir/output" -File -Recurse | Select-Object -First 1
if ($usedOutput) { throw '发布目录 output 中包含用户或测试产物，请改用干净发布目录' }
$sevenZip = Join-Path ${env:ProgramFiles} '7-Zip/7z.exe'
if (Test-Path -LiteralPath $zipPath) { throw "压缩包已存在：$zipPath，请使用新的版本号或移走旧包" }
if (Test-Path -LiteralPath $sevenZip) {
  Push-Location (Split-Path -Parent $releaseDir)
  try { & $sevenZip a -tzip -mx=5 $zipPath 'NDTOOL' | Out-Null; if ($LASTEXITCODE) { throw '压缩失败' }; & $sevenZip t $zipPath; if ($LASTEXITCODE) { throw '压缩包校验失败' } }
  finally { Pop-Location }
} else { Compress-Archive -LiteralPath $releaseDir -DestinationPath $zipPath -CompressionLevel Optimal }
$hash = (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
[System.IO.File]::WriteAllText("$zipPath.sha256", "$hash  $([System.IO.Path]::GetFileName($zipPath))`n")
Get-Item -LiteralPath $zipPath | Select-Object FullName,Length
