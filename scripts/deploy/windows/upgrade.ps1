# Woodpecker 升级（Windows 服务，pwsh 版；cmd 等价版见 upgrade.cmd）。
# git pull → 重新构建（内嵌前端）→ 备份数据库 → 停服 → 换二进制 → 起服（迁移随启动自动执行）。
#Requires -RunAsAdministrator
param(
  [string]$Repo = (Get-Location).Path,
  [string]$InstallDir = "$env:ProgramFiles\Woodpecker",
  [switch]$SkipPull,
  [switch]$SkipDbBackup
)

$ErrorActionPreference = 'Stop'
function Say($m) { Write-Host "[upgrade] $m" -ForegroundColor Green }
function Warn($m) { Write-Host "[warn] $m" -ForegroundColor Yellow }
function Die($m) { Write-Host "[fail] $m" -ForegroundColor Red; exit 1 }

if (-not (Test-Path "$InstallDir\woodpecker.exe")) { Die "未检测到已安装服务（先运行 install.ps1）" }
if (-not (Test-Path "$Repo\go.mod")) { Die "-Repo 指向的不是仓库根目录：$Repo" }

if (-not $SkipPull) {
  Say "拉取最新代码（git pull）..."
  Push-Location $Repo
  try { git pull --ff-only; if ($LASTEXITCODE) { Die "git pull 失败" } } finally { Pop-Location }
}

Say "重新构建（npm + go）..."
Push-Location "$Repo\web"
try {
  npm ci --silent; if ($LASTEXITCODE) { Die "npm ci 失败" }
  npm run build --silent; if ($LASTEXITCODE) { Die "前端构建失败" }
} finally { Pop-Location }
Push-Location $Repo
try {
  go run scripts/embed_web.go; if ($LASTEXITCODE) { Die "拷贝 embed 产物失败" }
  $env:CGO_ENABLED = '0'
  $version = git describe --tags --always --dirty; if ($LASTEXITCODE -ne 0 -or -not $version) { $version = 'dev' }
  $commit = git rev-parse --short HEAD; if ($LASTEXITCODE -ne 0 -or -not $commit) { $commit = 'unknown' }
  $buildTime = [DateTime]::UtcNow.ToString('o')
  $ldflags = "-s -w -X woodpecker/internal/handler.BuildVersion=$version -X woodpecker/internal/handler.BuildCommit=$commit -X woodpecker/internal/handler.BuildTime=$buildTime"
  go build -trimpath -ldflags $ldflags -o "$Repo\bin\woodpecker.exe" .\cmd\server
  if ($LASTEXITCODE) { Die "后端构建失败" }
} finally { Pop-Location }

if ($SkipDbBackup) {
  Warn '已指定 -SkipDbBackup，跳过数据库备份；数据库迁移通常没有 down 通道，失败后可能无法回滚。'
} else {
  $backupScript = Join-Path $PSScriptRoot 'backup-db.ps1'
  if (-not (Test-Path -LiteralPath $backupScript -PathType Leaf)) {
    Die "缺少数据库备份脚本：$backupScript；请补齐脚本后重试，或明确使用 -SkipDbBackup 跳过。"
  }
  Say '停服前备份数据库...'
  # 独立进程执行：backup-db.ps1 的 exit 0/1 只结束备份进程，不会提前退出升级脚本。
  $powerShellExe = Join-Path $PSHOME $(if ($PSVersionTable.PSEdition -eq 'Core') { 'pwsh.exe' } else { 'powershell.exe' })
  if (-not (Test-Path -LiteralPath $powerShellExe -PathType Leaf)) { $powerShellExe = 'powershell.exe' }
  $previousErrorActionPreference = $ErrorActionPreference
  $backupExitCode = 1
  try {
    # pg_dump 的进度信息可能经 stderr 输出，只以子进程退出码判断备份成败。
    $ErrorActionPreference = 'Continue'
    & $powerShellExe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $backupScript -InstallDir $InstallDir
    $backupExitCode = $LASTEXITCODE
  } catch {
    Die "无法启动数据库备份进程：$($_.Exception.Message)"
  } finally {
    $ErrorActionPreference = $previousErrorActionPreference
  }
  if ($backupExitCode -ne 0) {
    Die '数据库备份失败，升级已中止；服务尚未停止、二进制尚未替换。请按上述提示修复后重试，或明确使用 -SkipDbBackup 跳过（不建议）。'
  }
}

Say "停服 → 换二进制 → 起服（迁移随启动自动执行）..."
sc.exe stop Woodpecker | Out-Null
# 等待服务真正停止（STOP_PENDING → STOPPED）
for ($i = 0; $i -lt 20; $i++) {
  $s = (sc.exe query Woodpecker | Select-String 'STATE').ToString()
  if ($s -match 'STOPPED') { break }
  Start-Sleep -Seconds 1
}
Copy-Item "$Repo\bin\woodpecker.exe" "$InstallDir\woodpecker.exe" -Force
sc.exe start Woodpecker | Out-Null

Start-Sleep -Seconds 3
for ($i = 1; $i -le 10; $i++) {
  try {
    Invoke-WebRequest -Uri "http://127.0.0.1:8080/api/v1/healthz" -UseBasicParsing -TimeoutSec 3 | Out-Null
    Say "升级完成。"
    exit 0
  } catch { Start-Sleep -Seconds 2 }
}
Write-Host "[warn] 健康检查未通过（应用日志/事件查看器排查）。" -ForegroundColor Yellow
exit 1
