# Woodpecker 数据库备份（Windows，PostgreSQL custom format）。
# 从 <InstallDir>\.env 读取 DATABASE_URL，成功后保留最近 14 份。
#Requires -Version 5.1
[CmdletBinding()]
param(
  [string]$InstallDir = "$env:ProgramFiles\Woodpecker",
  [string]$BackupDir = "$env:ProgramData\Woodpecker\backups"
)

$ErrorActionPreference = 'Stop'
$KeepCount = 14

function Say($m) { Write-Host "[db-backup] $m" -ForegroundColor Green }
function Warn($m) { Write-Host "[warn] $m" -ForegroundColor Yellow }
function Die($m) {
  Write-Host "[fail] $m" -ForegroundColor Red
  Write-Host '[hint] 请修复后重试；若已另行完成可恢复备份，并确认数据库迁移通常无法自动回滚的风险，可在升级时显式指定 -SkipDbBackup（upgrade.cmd 使用 /skip-db-backup）跳过。' -ForegroundColor Yellow
  exit 1
}

function ConvertFrom-DotEnvValue {
  param([string]$Raw)

  $value = $Raw.TrimStart()
  if ($value.Length -eq 0) { return '' }

  if ($value[0] -eq '"') {
    $builder = New-Object System.Text.StringBuilder
    $escaped = $false
    $closed = $false
    $rest = ''
    for ($i = 1; $i -lt $value.Length; $i++) {
      $ch = $value[$i]
      if ($escaped) {
        if ($ch -eq 'n') { [void]$builder.Append("`n") }
        elseif ($ch -eq 'r') { [void]$builder.Append("`r") }
        elseif ($ch -eq 't') { [void]$builder.Append("`t") }
        elseif ($ch -eq '"' -or $ch -eq '\') { [void]$builder.Append($ch) }
        else { [void]$builder.Append('\'); [void]$builder.Append($ch) }
        $escaped = $false
        continue
      }
      if ($ch -eq '\') {
        $escaped = $true
        continue
      }
      if ($ch -eq '"') {
        $closed = $true
        $rest = $value.Substring($i + 1).Trim()
        break
      }
      [void]$builder.Append($ch)
    }
    if (-not $closed -or ($rest.Length -gt 0 -and $rest[0] -ne '#')) {
      Die '.env 中 DATABASE_URL 的双引号未正确闭合，或结束引号后存在多余内容。'
    }
    return $builder.ToString()
  }

  if ($value[0] -eq "'") {
    $end = $value.IndexOf("'", 1)
    if ($end -lt 0) { Die '.env 中 DATABASE_URL 的单引号未正确闭合。' }
    $rest = $value.Substring($end + 1).Trim()
    if ($rest.Length -gt 0 -and $rest[0] -ne '#') {
      Die '.env 中 DATABASE_URL 的结束引号后存在多余内容。'
    }
    return $value.Substring(1, $end - 1)
  }

  # 未加引号时，仅把行首或空白后的 # 当作注释，避免误删密码中的 #。
  $commentIndex = -1
  for ($i = 0; $i -lt $value.Length; $i++) {
    if ($value[$i] -eq '#' -and ($i -eq 0 -or [char]::IsWhiteSpace($value[$i - 1]))) {
      $commentIndex = $i
      break
    }
  }
  if ($commentIndex -ge 0) { $value = $value.Substring(0, $commentIndex) }
  return $value.Trim()
}

function Get-DatabaseUrlFromEnv {
  param([string]$Path)

  # 显式按 UTF-8 读取，避免中文注释受系统 ANSI 代码页影响。
  $lines = [System.IO.File]::ReadAllLines($Path, [System.Text.Encoding]::UTF8)
  $databaseUrl = ''
  foreach ($line in $lines) {
    # godotenv 解析为 map，同一文件内后出现的同名键覆盖先出现的值。
    if ($line -match '^\s*(?:export\s+)?DATABASE_URL\s*=\s*(.*)$') {
      $databaseUrl = ConvertFrom-DotEnvValue -Raw $Matches[1]
    }
  }
  return $databaseUrl
}

function Find-PgDump {
  $command = Get-Command 'pg_dump.exe' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
  if (-not $command) {
    $command = Get-Command 'pg_dump' -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
  }
  if ($command) {
    $path = $command.Source
    if (-not $path) { $path = $command.Path }
    if ($path -and (Test-Path -LiteralPath $path -PathType Leaf)) { return $path }
  }

  $direct = 'D:\PostgreSQL\bin\pg_dump.exe'
  if (Test-Path -LiteralPath $direct -PathType Leaf) { return $direct }

  # 同时覆盖 D:\PostgreSQL\<版本>\bin 与 C:\Program Files\PostgreSQL\<版本>\bin。
  $patterns = @(
    'D:\PostgreSQL\*\bin\pg_dump.exe',
    'C:\Program Files\PostgreSQL\*\bin\pg_dump.exe'
  )
  foreach ($pattern in $patterns) {
    $items = @(Get-Item -Path $pattern -ErrorAction SilentlyContinue | Where-Object { -not $_.PSIsContainer })
    if ($items.Count -gt 0) {
      return ($items | Sort-Object FullName -Descending | Select-Object -First 1).FullName
    }
  }
  return $null
}

if (-not (Test-Path -LiteralPath $InstallDir -PathType Container)) {
  Die "未找到安装目录：$InstallDir；请用 -InstallDir 指定 Woodpecker 安装目录。"
}

$envFile = Join-Path $InstallDir '.env'
if (-not (Test-Path -LiteralPath $envFile -PathType Leaf)) {
  Die "未找到 $envFile，无法读取 DATABASE_URL；请确认 -InstallDir 指向包含 .env 的安装目录。"
}

try {
  $databaseUrl = Get-DatabaseUrlFromEnv -Path $envFile
} catch {
  Die "读取或解析 $envFile 失败：$($_.Exception.Message)"
}
if ([string]::IsNullOrWhiteSpace($databaseUrl)) {
  Die "$envFile 未配置有效的 DATABASE_URL；请填写 PostgreSQL 连接串（支持单/双引号及行尾注释）。"
}

$pgDump = Find-PgDump
if (-not $pgDump) {
  Die '未找到 pg_dump.exe；请安装与数据库版本匹配的 PostgreSQL 客户端工具并加入 PATH，或放到 D:\PostgreSQL\bin、C:\Program Files\PostgreSQL\<版本>\bin。'
}

try {
  New-Item -ItemType Directory -Path $BackupDir -Force | Out-Null
} catch {
  Die "无法创建备份目录 $BackupDir：$($_.Exception.Message)；请用 -BackupDir 指定可写目录。"
}

$backupFile = Join-Path $BackupDir ("woodpecker-{0}.dump" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
if (Test-Path -LiteralPath $backupFile) {
  Die "目标备份文件已存在：$backupFile；为避免覆盖旧备份，请稍后重试，或用 -BackupDir 指定其他目录。"
}
Say "使用 pg_dump：$pgDump"
Say "开始备份数据库到：$backupFile"

$previousErrorActionPreference = $ErrorActionPreference
$exitCode = 1
try {
  # pg_dump 的进度/警告可能写入 stderr，只以退出码判断成败。
  $ErrorActionPreference = 'Continue'
  & $pgDump $databaseUrl '--format=custom' '--no-password' "--file=$backupFile"
  $exitCode = $LASTEXITCODE
} catch {
  Warn "pg_dump 执行异常：$($_.Exception.Message)"
} finally {
  $ErrorActionPreference = $previousErrorActionPreference
}

$backupItem = Get-Item -LiteralPath $backupFile -ErrorAction SilentlyContinue
if ($exitCode -ne 0 -or -not $backupItem -or $backupItem.Length -le 0) {
  Remove-Item -LiteralPath $backupFile -Force -ErrorAction SilentlyContinue
  Die "数据库备份失败（pg_dump 退出码 $exitCode）；请检查 DATABASE_URL、数据库连通性/账号权限，以及 pg_dump 与服务器版本是否匹配。"
}

Say "数据库备份成功（$([math]::Round($backupItem.Length / 1MB, 2)) MB）。"

try {
  $allBackups = @(Get-ChildItem -LiteralPath $BackupDir -File -Filter 'woodpecker-*.dump' |
    Where-Object { $_.Name -match '^woodpecker-\d{8}-\d{6}\.dump$' } |
    Sort-Object Name -Descending)
  $obsolete = @($allBackups | Select-Object -Skip $KeepCount)
  foreach ($oldBackup in $obsolete) {
    Remove-Item -LiteralPath $oldBackup.FullName -Force -ErrorAction Stop
  }
  if ($obsolete.Count -gt 0) {
    Say "已清理 $($obsolete.Count) 份旧备份，当前保留最近 $KeepCount 份。"
  } else {
    Say "当前备份数量不超过 $KeepCount 份，无需清理。"
  }
} catch {
  Warn "清理旧备份失败：$($_.Exception.Message)；本次备份已成功，可稍后手工清理 $BackupDir。"
}

Say "备份完成：$backupFile"
exit 0
