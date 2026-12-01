#!/usr/bin/env bash
# Woodpecker 升级（Linux）：备份门禁 → 拉取最新代码 → 重新构建（内嵌前端）→ 停服换二进制 → 起服。
# 迁移在服务启动时自动执行（自研 runner：幂等 + advisory lock，见 internal/database）；
# 回滚手段 = 恢复升级前 pg_dump 快照（迁移无 down，见运行手册 §2）。
#
# 用法：sudo bash upgrade.sh [--repo /path/to/woodpecker] [--skip-pull] [--no-backup]
set -euo pipefail

REPO_DIR="$(pwd)"
INSTALL_DIR="/opt/woodpecker"
BACKUP_DIR="/var/backups/woodpecker"
SKIP_PULL=0
NO_BACKUP=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --repo)      REPO_DIR="$2"; shift 2 ;;
    --skip-pull) SKIP_PULL=1; shift ;;
    --no-backup) NO_BACKUP=1; shift ;;
    *) echo "未知参数: $1"; exit 2 ;;
  esac
done

say()  { echo -e "\033[1;32m[upgrade]\033[0m $*"; }
warn() { echo -e "\033[1;33m[warn]\033[0m $*"; }
die()  { echo -e "\033[1;31m[fail]\033[0m $*"; exit 1; }

[[ $EUID -eq 0 ]] || die "请用 root/sudo 运行"
[[ -x "$INSTALL_DIR/woodpecker" ]] || die "未检测到已安装服务（先运行 install.sh）"
[[ -f "$REPO_DIR/go.mod" ]] || die "--repo 指向的不是仓库根目录：$REPO_DIR"

# 备份门禁（阶段三-10）：升级可能触发迁移（只增不改，但无 down）——先快照再升级。
# pg_dump 不可用或未配置 DATABASE_URL 时不阻断升级，仅告警（此时回滚手段只剩代码回退）。
do_backup() {
  [[ $NO_BACKUP -eq 1 ]] && { warn "已指定 --no-backup，跳过数据库备份"; return 0; }
  local env_file="$INSTALL_DIR/.env"
  [[ -f "$env_file" ]] || { warn "未找到 $env_file，跳过备份（Docker 部署请用运行手册 §2 手动备份）"; return 0; }
  local dsn
  dsn="$(grep -E '^DATABASE_URL=' "$env_file" | head -n1 | cut -d= -f2- | tr -d "\"'")"
  [[ -n "$dsn" ]] || { warn ".env 未配置 DATABASE_URL，跳过备份"; return 0; }
  command -v pg_dump >/dev/null 2>&1 || { warn "pg_dump 不在 PATH，跳过备份（apt install postgresql-client 后重试可自动备份）"; return 0; }
  mkdir -p "$BACKUP_DIR"
  local out="$BACKUP_DIR/woodpecker-$(date +%F-%H%M%S).dump"
  say "备份数据库（pg_dump 门禁）..."
  if pg_dump "$dsn" -Fc -f "$out"; then
    say "备份完成：$out"
    # 保留最近 14 份
    ls -1t "$BACKUP_DIR"/woodpecker-*.dump 2>/dev/null | tail -n +15 | xargs -r rm -f --
  else
    die "数据库备份失败：中止升级（迁移无 down，请先解决备份：检查 DSN/网络/密码，或显式 --no-backup 跳过）"
  fi
}

if [[ $SKIP_PULL -eq 0 ]]; then
  say "拉取最新代码（git pull）..."
  (cd "$REPO_DIR" && git pull --ff-only)
fi

say "重新构建（npm + go）..."
(cd "$REPO_DIR/web" && npm ci --silent)
(cd "$REPO_DIR/web" && npm run build --silent)
(cd "$REPO_DIR" && go run scripts/embed_web.go)
(cd "$REPO_DIR" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$REPO_DIR/bin/woodpecker" ./cmd/server)

do_backup

say "停服 → 换二进制 → 起服（迁移随启动自动执行）..."
systemctl stop woodpecker
install -m 750 -o woodpecker -g woodpecker "$REPO_DIR/bin/woodpecker" "$INSTALL_DIR/woodpecker"
systemctl start woodpecker

sleep 2
for i in $(seq 1 10); do
  if curl -fsS "http://127.0.0.1:8080/api/v1/healthz" >/dev/null 2>&1; then
    say "升级完成：$(systemctl show -p ActiveState --value woodpecker)"
    exit 0
  fi
  sleep 2
done
echo -e "\033[1;33m[warn]\033[0m 健康检查未通过：journalctl -u woodpecker -n 50 --no-pager"
exit 1
