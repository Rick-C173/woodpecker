#Requires -Version 5.1
<#
.SYNOPSIS
  在 Windows 本地构建 Woodpecker Linux 二进制，并上传到服务器发布。

.DESCRIPTION
  构建当前工作区（包含未提交改动）：npm build -> embed_web -> GOOS=linux go build。
  服务器只执行 SHA256 校验、可选数据库备份、旧二进制备份、替换、重启和健康检查，
  不在服务器安装依赖或编译。服务器需已有 /opt/woodpecker 和 woodpecker systemd 服务。

.PARAMETER Server
  SSH 目标，例如 root@1.2.3.4 或 ~/.ssh/config 中的主机别名。
  默认读取 WOODPECKER_DEPLOY_SERVER，未设置时使用 root@47.108.65.68。

.PARAMETER SkipNpmCi
  跳过 npm ci，直接使用现有 node_modules。首次构建或依赖有变化时不要使用。

.PARAMETER SkipDbBackup
  跳过部署前 pg_dump。数据库迁移通常没有 down 通道，不建议跳过。

.PARAMETER BuildOnly
  只在本地构建，不上传、不发布，用于验证构建产物。

.EXAMPLE
  .\deploy-linux.ps1

.EXAMPLE
  .\deploy-linux.ps1 -Server root@203.0.113.10 -SkipNpmCi

.EXAMPLE
  .\deploy-linux.ps1 -BuildOnly
#>
[CmdletBinding()]
param(
  [string]$Server = $(if ($env:WOODPECKER_DEPLOY_SERVER) { $env:WOODPECKER_DEPLOY_SERVER } else { 'root@47.108.65.68' }),
  [string]$Repo = '',
  [string]$InstallDir = '/opt/woodpecker',
  [string]$Service = 'woodpecker',
  [switch]$SkipNpmCi,
  [switch]$SkipDbBackup,
  [switch]$BuildOnly
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

function Say([string]$Message) { Write-Host "[local-build] $Message" -ForegroundColor Green }
function Warn([string]$Message) { Write-Host "[warn] $Message" -ForegroundColor Yellow }
function Fail([string]$Message) { Write-Host "[fail] $Message" -ForegroundColor Red; exit 1 }

function Invoke-Native {
  param(
    [Parameter(Mandatory = $true)][string]$FilePath,
    [Parameter(Mandatory = $true)][string[]]$Arguments,
    [string]$WorkingDirectory
  )
  if ($WorkingDirectory) { Push-Location $WorkingDirectory }
  $previousEap = $ErrorActionPreference
  try {
    # 原生命令常把进度/警告写到 stderr；只按退出码判断成败。
    $ErrorActionPreference = 'Continue'
    & $FilePath @Arguments
    $exitCode = $LASTEXITCODE
    if ($exitCode -ne 0) {
      throw "$FilePath 退出码 $exitCode"
    }
  } finally {
    $ErrorActionPreference = $previousEap
    if ($WorkingDirectory) { Pop-Location }
  }
}

function Assert-SafeRemoteToken {
  param([string]$Value, [string]$Name)
  if ($Value -notmatch '^/[A-Za-z0-9._/-]+$' -or $Value -match '(^|/)\.\.(/|$)') {
    throw "$Name 不是安全的 Linux 绝对路径：$Value"
  }
}

if (-not $Repo) { $Repo = Join-Path $PSScriptRoot '..\..\..' }
$Repo = (Resolve-Path $Repo).Path
foreach ($relative in @('go.mod', 'web\package.json', 'scripts\embed_web.go', 'scripts\deploy\linux\upgrade.sh')) {
  if (-not (Test-Path (Join-Path $Repo $relative))) { Fail "仓库缺少 $relative：$Repo" }
}

foreach ($command in @('go', 'node', 'npm', 'git', 'ssh', 'scp')) {
  if (-not (Get-Command $command -ErrorAction SilentlyContinue)) { Fail "缺少命令：$command" }
}

Assert-SafeRemoteToken $InstallDir 'InstallDir'
if ($Service -notmatch '^[A-Za-z0-9_.@-]+$') { Fail "Service 含非法字符：$Service" }

# go run embed_web.go 必须使用本机 GOOS；只有最终 go build 才交叉编译 Linux。
$savedEnv = @{
  CGO_ENABLED = $env:CGO_ENABLED
  GOOS = $env:GOOS
  GOARCH = $env:GOARCH
}
$stage = Join-Path $env:TEMP "woodpecker-release-$PID-$([guid]::NewGuid().ToString('N'))"
New-Item -ItemType Directory -Path $stage -Force | Out-Null
$remoteDir = "/tmp/woodpecker-release-$([guid]::NewGuid().ToString('N'))"
$remoteCreated = $false
$remoteCommand = $null

try {
  Push-Location $Repo
  try {
    $commit = (& git rev-parse --short HEAD).Trim()
    if ($LASTEXITCODE -ne 0) { throw '无法获取 git commit；请在 Git 仓库中执行' }
    $changes = @(& git status --porcelain)
    if ($LASTEXITCODE -ne 0) { throw 'git status 失败' }
    if ($changes.Count -gt 0) {
      $commit = "$commit-dirty"
      Warn "当前工作区有 $($changes.Count) 项改动，本次二进制会包含这些改动（包括未跟踪源码）。"
    }
  } finally { Pop-Location }

  Say "提交标识：$commit"
  Say "Go：$(go version)；Node：$(node --version)"

  Push-Location (Join-Path $Repo 'web')
  try {
    if (-not $SkipNpmCi) {
      if (Test-Path 'package-lock.json') {
        Say '安装前端依赖（npm ci）...'
        Invoke-Native -FilePath 'npm' -Arguments @('ci', '--no-audit', '--no-fund', '--registry=https://registry.npmmirror.com')
      } else {
        Say '安装前端依赖（npm install）...'
        Invoke-Native -FilePath 'npm' -Arguments @('install', '--no-audit', '--no-fund', '--registry=https://registry.npmmirror.com')
      }
    } else {
      Warn '已跳过 npm ci，使用现有 node_modules。'
    }

    Say '构建前端...'
    Invoke-Native -FilePath 'npm' -Arguments @('run', 'build')
  } finally { Pop-Location }

  $indexPath = Join-Path $Repo 'web\dist\index.html'
  if (-not (Test-Path $indexPath)) { Fail '前端构建后缺少 web/dist/index.html' }
  $indexHtml = [System.IO.File]::ReadAllText($indexPath)
  $assetMatch = [regex]::Match($indexHtml, 'assets/index-[^"''\s>]+\.js')
  if (-not $assetMatch.Success) { Fail '无法从 web/dist/index.html 解析 assets/index-*.js' }
  $frontendAsset = $assetMatch.Value
  if ($frontendAsset -notmatch '^assets/[A-Za-z0-9._-]+\.js$') { Fail "前端资源名不符合预期：$frontendAsset" }
  Say "前端入口：$frontendAsset"

  $env:CGO_ENABLED = '0'
  Remove-Item Env:GOOS -ErrorAction SilentlyContinue
  Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
  Say '内嵌前端...'
  Invoke-Native -FilePath 'go' -Arguments @('run', 'scripts/embed_web.go') -WorkingDirectory $Repo

  $env:GOOS = 'linux'
  $env:GOARCH = 'amd64'
  $binaryPath = Join-Path $Repo 'bin\woodpecker-linux-amd64'
  Say '交叉编译 linux/amd64 单二进制...'
  Invoke-Native -FilePath 'go' -Arguments @(
    'build', '-trimpath', '-ldflags', '-s -w', '-o', $binaryPath, './cmd/server'
  ) -WorkingDirectory $Repo

  if (-not (Test-Path $binaryPath)) { Fail "构建产物不存在：$binaryPath" }
  $sha256 = (Get-FileHash -Algorithm SHA256 $binaryPath).Hash.ToLowerInvariant()
  $sizeMB = [math]::Round((Get-Item $binaryPath).Length / 1MB, 1)
  Say "构建完成：$binaryPath（${sizeMB} MB）"
  Say "SHA256：$sha256"

  if ($BuildOnly) {
    Say '-BuildOnly 已指定，不上传、不重启服务。'
    return
  }

  $stagedBinary = Join-Path $stage 'woodpecker.new'
  Copy-Item -LiteralPath $binaryPath -Destination $stagedBinary -Force

  # 统一为 LF、无 BOM，避免 Windows 工作区换行影响远端 bash。
  $releaseScript = Join-Path $stage 'release.sh'
  $scriptText = [System.IO.File]::ReadAllText((Join-Path $Repo 'scripts\deploy\linux\upgrade.sh'))
  $scriptText = $scriptText -replace "`r`n", "`n" -replace "`r", "`n"
  [System.IO.File]::WriteAllText(
    $releaseScript,
    $scriptText,
    (New-Object System.Text.UTF8Encoding($false))
  )

  $sshOptions = @(
    '-o', 'ConnectTimeout=20',
    '-o', 'ServerAliveInterval=15',
    '-o', 'ServerAliveCountMax=4'
  )

  Say "连接服务器并创建临时目录：$Server"
  $mkdirCommand = "umask 077; mkdir -p '$remoteDir' && test -w '$remoteDir'"
  Invoke-Native -FilePath 'ssh' -Arguments ($sshOptions + @($Server, $mkdirCommand))
  $remoteCreated = $true

  Say '上传二进制和发布脚本...'
  $remoteTarget = "${Server}:$remoteDir/"
  Invoke-Native -FilePath 'scp' -Arguments ($sshOptions + @($stagedBinary, $releaseScript, $remoteTarget))

  $remoteCommand = "bash '$remoteDir/release.sh'" +
    " --binary '$remoteDir/woodpecker.new'" +
    " --expected-sha256 '$sha256'" +
    " --commit '$commit'" +
    " --frontend '$frontendAsset'" +
    " --install-dir '$InstallDir'" +
    " --service '$Service'"
  if ($SkipDbBackup) { $remoteCommand += ' --skip-db-backup' }

  Say '远端校验、备份并发布（不会在服务器编译）...'
  Invoke-Native -FilePath 'ssh' -Arguments ($sshOptions + @($Server, $remoteCommand))

  Say '发布成功。'
  Say "commit=$commit"
  Say "binary_sha256=$sha256"

  try {
    Invoke-Native -FilePath 'ssh' -Arguments ($sshOptions + @($Server, "rm -rf -- '$remoteDir'"))
    $remoteCreated = $false
  } catch {
    Warn "远端临时目录清理失败，可手动删除：$remoteDir"
  }
} catch {
  Write-Host ''
  Write-Host "[fail] $($_.Exception.Message)" -ForegroundColor Red
  if ($remoteCreated) {
    Write-Host "[fail] 发布未确认成功；远端产物保留在 $remoteDir，便于排查或重试。" -ForegroundColor Yellow
    Write-Host '[fail] 若脚本已执行到停服/替换步骤，请先查看 systemctl status woodpecker 和 journalctl -u woodpecker -n 80。' -ForegroundColor Yellow
  }
  exit 1
} finally {
  foreach ($name in @('CGO_ENABLED', 'GOOS', 'GOARCH')) {
    $oldValue = $savedEnv[$name]
    if ($null -eq $oldValue) {
      Remove-Item "Env:$name" -ErrorAction SilentlyContinue
    } else {
      Set-Item "Env:$name" $oldValue
    }
  }
  if (Test-Path $stage) { Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue }
}
