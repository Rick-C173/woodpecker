# Windows 部署脚本说明

两版脚本行为完全一致，按使用习惯任选其一（均需**管理员权限**）：

| 操作 | pwsh | cmd |
|---|---|---|
| 安装 | `.\install.ps1 [-Repo ...] [-InstallDir ...] [-DataDir ...] [-Port 8080]` | `install.cmd [Repo] [安装目录] [数据目录] [端口]` |
| 升级 | `.\upgrade.ps1 [-Repo ...] [-SkipPull] [-SkipDbBackup]` | `upgrade.cmd [Repo] [/skip-pull] [/skip-db-backup]` |
| 仅备份数据库 | `.\backup-db.ps1 [-InstallDir ...] [-BackupDir ...]` | 由升级脚本自动调用，也可直接用 PowerShell 执行 |
| 卸载 | `.\uninstall.ps1 [-Purge]` | `uninstall.cmd [/purge]` |

pwsh 策略受限时可用：`powershell -ExecutionPolicy Bypass -File .\install.ps1`（`upgrade.ps1`、`backup-db.ps1` 同理）。

## 要点

- **服务**：`Woodpecker`（sc.exe 注册，开机自启，失败 1 分钟后自动重启）。进程以 `--svc` 模式
  响应 SCM 控制协议（cmd/server/svc_windows.go），Stop 走与应用内 SIGTERM 相同的优雅关闭链路。
- **配置**：`.env` 放在二进制同目录（服务启动自动切换工作目录到 exe 所在目录后由 godotenv 读取）。
  模板 `deploy/.env.production.example`，`CHANGE_ME` 必须替换，否则生产模式拒绝启动。
- **数据**：`<DataDir>\uploads`（上传/staging 目录，api 与 worker 共用同进程无需挂载）。
  卸载默认保留数据目录与数据库，`/purge`（`-Purge`）才删数据；PostgreSQL 始终手动清理。
- **升级前数据库备份**：默认在构建成功后、**停服和替换二进制之前**调用 `backup-db.ps1`。
  脚本从 `<InstallDir>\.env` 读取 `DATABASE_URL`（支持单/双引号和注释），优先使用 PATH 中的
  `pg_dump.exe`，也搜索 `D:\PostgreSQL\bin`、`C:\Program Files\PostgreSQL\<版本>\bin`；
  以 custom format 写入 `%ProgramData%\Woodpecker\backups\woodpecker-yyyyMMdd-HHmmss.dump`，
  成功后保留最近 **14** 份。缺少 DSN、`pg_dump` 或备份失败都会中止升级，此时旧服务仍在运行。
  可手工执行 `.\backup-db.ps1 -InstallDir "..." -BackupDir "..."`；恢复使用
  `pg_restore --clean --if-exists --dbname=<DATABASE_URL> <备份文件>`（按实际恢复流程调整，
  恢复前先确认目标库和连接）。只有明确接受风险时才用 `-SkipDbBackup` 或 `/skip-db-backup`
  继续；该开关可与 `-SkipPull`/`/skip-pull` 组合，cmd 的两个开关可任意顺序排列。
- **安装目录记录**：写注册表 `HKLM\SOFTWARE\Woodpecker`（InstallDir/DataDir），upgrade/uninstall
  据此定位非默认路径。
- **端口**：默认 8080，install 时可用参数改；脚本同步加防火墙入站规则。
- **日志**：默认输出到 Windows 事件流（控制台模式）；排查问题时控制台直跑
  `<安装目录>\woodpecker.exe`（不带 --svc）看实时输出，或 `.env` 设 `LOG_TO_FILE=true` 落盘。
- **前端**：内嵌在二进制里（构建链路自动执行 npm build → embed → go build），浏览器直接访问
  `http://<本机>:8080`。如企业已有 nginx/网关托管前端，见 `../nginx/woodpecker.conf.template`。

## 本地构建并发布到 Linux 服务器

`deploy-linux.ps1` 在 Windows 当前工作区完成前端构建、前端内嵌和 `linux/amd64` 交叉编译，
再通过系统 OpenSSH 上传；**服务器不安装 Go/Node，也不执行编译**。要求本机有 Go 1.27+、
Node 22+、Git、ssh/scp，且已能登录服务器（密钥或 ssh-agent；脚本不保存密码）。

```powershell
# 默认发布到 root@47.108.65.68，部署前执行 pg_dump 并备份旧二进制
.\scripts\deploy\windows\deploy-linux.ps1

# 指定服务器；依赖未变化时可跳过 npm ci
.\scripts\deploy\windows\deploy-linux.ps1 -Server root@203.0.113.10 -SkipNpmCi

# 只构建，不上传、不重启
.\scripts\deploy\windows\deploy-linux.ps1 -BuildOnly
```

也可用环境变量 `WOODPECKER_DEPLOY_SERVER` 设置默认 SSH 目标。其他参数：
`-Repo <仓库路径>`、`-InstallDir /opt/woodpecker`、`-Service woodpecker`、
`-SkipDbBackup`（不建议，数据库迁移通常没有 down 通道）。

注意：发布的是**当前工作区**内容，未提交改动和未跟踪的 Go/前端源码也会被编译进去；
有改动时版本标识会带 `-dirty`。远端会先校验 SHA256，再备份数据库和旧二进制，
重启后同时检查 `/api/v1/healthz` 与 `/api/v1/readyz`。失败时上传产物会保留在
`/tmp/woodpecker-release-*` 便于排查；数据库迁移本身不会自动回滚。

升级已有用户库时，如果 `.env` 未显式设置 `BOOTSTRAP_MODE`，脚本检测到 `users` 表非空后
会自动写入 `BOOTSTRAP_MODE=disabled` 并备份原 `.env`，避免新版本因缺少
`BOOTSTRAP_SYSADMIN_*` / `BOOTSTRAP_TENANT_ADMIN_*` 而拒绝启动；脚本不会创建管理员账号。
若需要使用新版双管理员引导，请先自行配置引导模式与账号，再执行发布。
