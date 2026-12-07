#!/usr/bin/env bash
# Woodpecker 升级：服务器本机构建，或发布本地交叉编译后上传的二进制。
#
# 用法（服务器本机构建）：
#   sudo woodpecker-deploy
#   sudo woodpecker-deploy --skip-pull
#   sudo woodpecker-deploy --skip-db-backup
#   sudo woodpecker-deploy --branch main
#
# 用法（Windows 本地构建脚本会自动传入，一般无需手工执行）：
#   sudo woodpecker-deploy --binary /tmp/release/woodpecker.new \
#     --expected-sha256 <64位SHA256> --commit <版本标识> \
#     --frontend assets/index-xxx.js
#
# 约定：
#   源码目录：/opt/woodpecker-src
#   安装目录：/opt/woodpecker（.env 不会被覆盖）
#   systemd 服务：woodpecker
#   工具链：/opt/woodpecker-tools（缺失时自动下载 Go/Node）
#   数据库备份：/var/backups/woodpecker（保留最近 14 份）
set -euo pipefail

REPO_URL="${REPO_URL:-https://github.com/Rick-C173/woodpecker.git}"
BRANCH="main"
REPO_DIR="/opt/woodpecker-src"
INSTALL_DIR="/opt/woodpecker"
TOOLS_DIR="/opt/woodpecker-tools"
SERVICE="woodpecker"
BACKUP_DIR="/var/backups/woodpecker"
GO_VERSION="1.27.4"
NODE_VERSION="22.22.3"
SKIP_PULL=0
SKIP_DB_BACKUP=0
BINARY=""
EXPECTED_SHA=""
COMMIT="unknown"
FRONTEND_ASSET="unknown"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --skip-pull) SKIP_PULL=1; shift ;;
    --skip-db-backup|--no-backup) SKIP_DB_BACKUP=1; shift ;;
    --repo)
      [[ $# -ge 2 ]] || { echo "--repo 缺少参数" >&2; exit 2; }
      REPO_DIR="$2"; shift 2 ;;
    --branch)
      [[ $# -ge 2 ]] || { echo "--branch 缺少参数" >&2; exit 2; }
      BRANCH="$2"; shift 2 ;;
    --install-dir)
      [[ $# -ge 2 ]] || { echo "--install-dir 缺少参数" >&2; exit 2; }
      INSTALL_DIR="$2"; shift 2 ;;
    --service)
      [[ $# -ge 2 ]] || { echo "--service 缺少参数" >&2; exit 2; }
      SERVICE="$2"; shift 2 ;;
    --binary)
      [[ $# -ge 2 ]] || { echo "--binary 缺少参数" >&2; exit 2; }
      BINARY="$2"; shift 2 ;;
    --expected-sha256)
      [[ $# -ge 2 ]] || { echo "--expected-sha256 缺少参数" >&2; exit 2; }
      EXPECTED_SHA="$2"; shift 2 ;;
    --commit)
      [[ $# -ge 2 ]] || { echo "--commit 缺少参数" >&2; exit 2; }
      COMMIT="$2"; shift 2 ;;
    --frontend)
      [[ $# -ge 2 ]] || { echo "--frontend 缺少参数" >&2; exit 2; }
      FRONTEND_ASSET="$2"; shift 2 ;;
    -h|--help)
      sed -n '2,24p' "$0"
      exit 0 ;;
    *) echo "未知参数：$1（--help 查看用法）" >&2; exit 2 ;;
  esac
done

say()  { echo -e "\033[1;32m[deploy]\033[0m $*"; }
warn() { echo -e "\033[1;33m[warn]\033[0m $*"; }
die()  { echo -e "\033[1;31m[fail]\033[0m $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "请使用 root 或 sudo 执行"
command -v systemctl >/dev/null 2>&1 || die "需要 systemd"
[[ -x "$INSTALL_DIR/woodpecker" ]] || die "未检测到 $INSTALL_DIR/woodpecker，请先完成首次安装"
command -v curl >/dev/null 2>&1 || die "缺少 curl"
command -v flock >/dev/null 2>&1 || die "缺少 flock"
command -v sha256sum >/dev/null 2>&1 || die "缺少 sha256sum"

[[ "$INSTALL_DIR" == /* && "$INSTALL_DIR" != *".."* ]] || die "--install-dir 必须是安全的绝对路径"
[[ "$SERVICE" =~ ^[A-Za-z0-9_.@-]+$ ]] || die "--service 含非法字符"
if [[ -n "$BINARY" ]]; then
  [[ -f "$BINARY" ]] || die "待发布二进制不存在：$BINARY"
  [[ "$EXPECTED_SHA" =~ ^[0-9a-fA-F]{64}$ ]] || die "--expected-sha256 必须是 64 位十六进制字符串"
  EXPECTED_SHA="${EXPECTED_SHA,,}"
  [[ "$COMMIT" =~ ^[A-Za-z0-9._-]+$ ]] || die "--commit 含非法字符"
  [[ "$FRONTEND_ASSET" =~ ^assets/[A-Za-z0-9._-]+\.js$ ]] || die "--frontend 资源名不合法"
fi

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64) GO_ARCH="amd64"; NODE_ARCH="x64" ;;
  aarch64|arm64) GO_ARCH="arm64"; NODE_ARCH="arm64" ;;
  *) die "不支持的架构：$ARCH" ;;
esac
if [[ -n "$BINARY" && "$ARCH" != "x86_64" ]]; then
  die "本地产物固定为 linux/amd64，当前服务器架构为 $ARCH，拒绝发布"
fi

TMP_DIR="$(mktemp -d /tmp/woodpecker-deploy.XXXXXX)"
trap 'rm -rf "$TMP_DIR"' EXIT

# 防并发：同一时间只允许一个部署进程。
exec 9>/run/lock/woodpecker-deploy.lock
if ! flock -n 9; then
  die "已有另一个部署任务在运行（/run/lock/woodpecker-deploy.lock）"
fi

download() {
  local out="$1"; shift
  local url
  for url in "$@"; do
    say "下载：$url"
    if curl -fL --retry 2 --connect-timeout 15 --max-time 1200 -o "$out" "$url"; then
      return 0
    fi
    rm -f "$out"
    warn "下载失败，尝试下一个源"
  done
  return 1
}

ensure_go() {
  GO_ROOT="$TOOLS_DIR/go"
  if [[ -x "$GO_ROOT/bin/go" ]] && "$GO_ROOT/bin/go" version 2>/dev/null | grep -q "go${GO_VERSION}"; then
    say "Go 已就绪：$("$GO_ROOT/bin/go" version)"
    return
  fi
  say "安装 Go ${GO_VERSION}（首次执行需要下载）..."
  mkdir -p "$TOOLS_DIR"
  local pkg="$TMP_DIR/go.tar.gz"
  download "$pkg" \
    "https://mirrors.aliyun.com/golang/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz" \
    "https://go.dev/dl/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz" \
    || die "Go 下载失败"
  mkdir -p "$TMP_DIR/go-extract"
  tar -xzf "$pkg" -C "$TMP_DIR/go-extract"
  rm -rf "$GO_ROOT"
  mv "$TMP_DIR/go-extract/go" "$GO_ROOT"
  "$GO_ROOT/bin/go" version
}

ensure_node() {
  NODE_ROOT="$TOOLS_DIR/node-v${NODE_VERSION}-linux-${NODE_ARCH}"
  if [[ -x "$NODE_ROOT/bin/node" ]] && "$NODE_ROOT/bin/node" --version 2>/dev/null | grep -q "v${NODE_VERSION}"; then
    say "Node 已就绪：$("$NODE_ROOT/bin/node" --version)"
    return
  fi
  say "安装 Node.js ${NODE_VERSION}（首次执行需要下载）..."
  mkdir -p "$TOOLS_DIR"
  local pkg="$TMP_DIR/node.tar.xz"
  local name="node-v${NODE_VERSION}-linux-${NODE_ARCH}"
  download "$pkg" \
    "https://registry.npmmirror.com/-/binary/node/v${NODE_VERSION}/${name}.tar.xz" \
    "https://mirrors.aliyun.com/nodejs-release/v${NODE_VERSION}/${name}.tar.xz" \
    "https://nodejs.org/dist/v${NODE_VERSION}/${name}.tar.xz" \
    || die "Node.js 下载失败"
  mkdir -p "$TMP_DIR/node-extract"
  tar -xJf "$pkg" -C "$TMP_DIR/node-extract"
  rm -rf "$NODE_ROOT"
  mv "$TMP_DIR/node-extract/$name" "$NODE_ROOT"
  "$NODE_ROOT/bin/node" --version
}

if [[ -z "$BINARY" ]]; then
command -v git >/dev/null 2>&1 || die "缺少 git"
command -v tar >/dev/null 2>&1 || die "缺少 tar"

ensure_go
ensure_node
export PATH="$GO_ROOT/bin:$NODE_ROOT/bin:$PATH"
export GOPROXY="${GOPROXY:-https://mirrors.aliyun.com/goproxy/,https://goproxy.cn,direct}"
# 1.6GB 小内存服务器：单包编译 + 更积极 GC，避免并发编译把系统拖入 swap 抖动。
export GOMAXPROCS=1
export GOGC=50
export NODE_OPTIONS="--max-old-space-size=768"

# ---- 拉取代码 ----
if [[ ! -d "$REPO_DIR/.git" ]]; then
  [[ ! -e "$REPO_DIR" ]] || die "$REPO_DIR 已存在但不是 Git 仓库，拒绝覆盖"
  say "首次克隆源码到 $REPO_DIR ..."
  git clone --branch "$BRANCH" "$REPO_URL" "$REPO_DIR"
else
  cd "$REPO_DIR"
  if [[ $SKIP_PULL -eq 0 ]]; then
    local_changes="$(git status --porcelain --untracked-files=no)"
    [[ -z "$local_changes" ]] || {
      echo "$local_changes"
      die "源码目录存在未提交的已跟踪文件修改，已中止；请先处理（脚本不会强制覆盖）"
    }
    current_branch="$(git rev-parse --abbrev-ref HEAD)"
    [[ "$current_branch" == "$BRANCH" ]] || die "当前分支为 $current_branch，不是 $BRANCH；请先切换"
    say "拉取 origin/$BRANCH（仅快进）..."
    git fetch origin "$BRANCH"
    ahead="$(git rev-list --count "origin/$BRANCH..HEAD")"
    behind="$(git rev-list --count "HEAD..origin/$BRANCH")"
    [[ "$ahead" -eq 0 ]] || die "本地有 $ahead 个未推送提交，已中止"
    if [[ "$behind" -gt 0 ]]; then
      git merge --ff-only "origin/$BRANCH"
      say "已快进 $behind 个提交"
    else
      say "代码已是最新"
    fi
  fi
fi

cd "$REPO_DIR"
[[ -f go.mod && -f web/package.json ]] || die "$REPO_DIR 不是 Woodpecker 仓库"
COMMIT="$(git rev-parse --short HEAD)"
say "部署提交：$COMMIT"

# ---- 构建（不影响正在运行的旧服务）----
say "安装前端依赖..."
(
  cd "$REPO_DIR/web"
  if [[ -f package-lock.json ]]; then
    npm ci --no-audit --no-fund --registry=https://registry.npmmirror.com
  else
    npm install --no-audit --no-fund --registry=https://registry.npmmirror.com
  fi
)

say "构建前端..."
(
  cd "$REPO_DIR/web"
  npm run build
)

FRONTEND_ASSET="$(grep -oE 'assets/index-[^"]+\.js' "$REPO_DIR/web/dist/index.html" | head -n1 || true)"
[[ -n "$FRONTEND_ASSET" ]] || die "无法从 web/dist/index.html 解析前端入口资源"
say "前端资源：$FRONTEND_ASSET"

say "内嵌前端并编译后端..."
go run scripts/embed_web.go
mkdir -p "$REPO_DIR/bin"
VERSION="$(git -C "$REPO_DIR" describe --tags --always --dirty 2>/dev/null || echo dev)"
COMMIT="$(git -C "$REPO_DIR" rev-parse --short HEAD 2>/dev/null || echo unknown)"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X woodpecker/internal/handler.BuildVersion=$VERSION -X woodpecker/internal/handler.BuildCommit=$COMMIT -X woodpecker/internal/handler.BuildTime=$BUILD_TIME"
CGO_ENABLED=0 go build -trimpath -ldflags "$LDFLAGS" -p 1 \
  -o "$REPO_DIR/bin/woodpecker-linux-amd64" ./cmd/server
BINARY="$REPO_DIR/bin/woodpecker-linux-amd64"
[[ -x "$BINARY" ]] || die "构建产物不存在：$BINARY"
else
  BINARY_SHA="$(sha256sum "$BINARY" | awk '{print $1}')"
  [[ "$BINARY_SHA" == "$EXPECTED_SHA" ]] || die "上传二进制 SHA256 不一致：期望 $EXPECTED_SHA，实际 $BINARY_SHA"
  say "SHA256 校验通过：$BINARY_SHA"
fi

[[ -f "$BINARY" ]] || die "待发布二进制不存在：$BINARY"
BINARY_SHA="$(sha256sum "$BINARY" | awk '{print $1}')"
say "部署版本：$COMMIT"
say "前端资源：$FRONTEND_ASSET"
say "二进制 SHA256：$BINARY_SHA"

# ---- 数据库备份（迁移无 down，默认先备份）----
if [[ $SKIP_DB_BACKUP -eq 1 ]]; then
  warn "已指定 --skip-db-backup，跳过数据库备份"
elif [[ -f "$INSTALL_DIR/.env" ]]; then
  DSN="$(grep -E '^DATABASE_URL=' "$INSTALL_DIR/.env" | head -n1 | cut -d= -f2- | tr -d "\"'")"
  if [[ -n "$DSN" ]] && command -v pg_dump >/dev/null 2>&1; then
    mkdir -p "$BACKUP_DIR"
    DB_BACKUP="$BACKUP_DIR/woodpecker-$(date +%F-%H%M%S).dump"
    say "备份数据库：$DB_BACKUP"
    pg_dump "$DSN" -Fc -f "$DB_BACKUP" || die "数据库备份失败，已中止；可修复后重试，或显式使用 --skip-db-backup"
    ls -1t "$BACKUP_DIR"/woodpecker-*.dump 2>/dev/null | tail -n +15 | xargs -r rm -f --
  else
    warn "未配置 DATABASE_URL 或缺少 pg_dump，跳过数据库备份"
  fi
else
  warn "未找到 $INSTALL_DIR/.env，跳过数据库备份"
fi

TS="$(date +%Y%m%d-%H%M%S)"

# ---- 旧库兼容：关闭新版本的缺失角色自动引导 ----
# 新版本默认 BOOTSTRAP_MODE=env；已有用户但缺少某类管理员时，会因未配置
# BOOTSTRAP_SYSADMIN_*/BOOTSTRAP_TENANT_ADMIN_* 而拒绝启动。
# 仅在用户未显式配置 BOOTSTRAP_MODE 且库中已有用户时自动关闭，绝不创建账号。
ENV_FILE="$INSTALL_DIR/.env"
if [[ -f "$ENV_FILE" ]] && ! grep -qE '^[[:space:]]*BOOTSTRAP_MODE=' "$ENV_FILE"; then
  DSN="$(grep -E '^DATABASE_URL=' "$ENV_FILE" | head -n1 | cut -d= -f2- | tr -d "\"'")"
  if [[ -n "$DSN" ]] && command -v psql >/dev/null 2>&1; then
    USER_COUNT="$(psql "$DSN" -tAc 'SELECT count(*) FROM users' 2>/dev/null | tr -d '[:space:]' || true)"
    if [[ "$USER_COUNT" =~ ^[0-9]+$ ]] && [[ "$USER_COUNT" -gt 0 ]]; then
      ENV_BACKUP="$ENV_FILE.bak-bootstrap-$TS"
      cp -a "$ENV_FILE" "$ENV_BACKUP"
      printf '\n# 升级已有用户库：未显式配置引导账号，关闭缺失角色自动创建。\nBOOTSTRAP_MODE=disabled\n' >> "$ENV_FILE"
      chown woodpecker:woodpecker "$ENV_FILE" 2>/dev/null || true
      chmod 600 "$ENV_FILE" 2>/dev/null || true
      warn "检测到 $USER_COUNT 个已有用户且未配置 BOOTSTRAP_MODE，已写入 BOOTSTRAP_MODE=disabled（原配置：$ENV_BACKUP）"
    fi
  else
    warn "无法检查 users 表（缺少 DATABASE_URL 或 psql）；若启动报“首次启动引导失败”，请显式设置 BOOTSTRAP_MODE=disabled"
  fi
fi

# ---- 替换并重启 ----
BINARY_BACKUP="$INSTALL_DIR/woodpecker.bak-$TS"
say "备份旧二进制：$BINARY_BACKUP"
cp -a "$INSTALL_DIR/woodpecker" "$BINARY_BACKUP"
install -m 750 -o woodpecker -g woodpecker "$BINARY" "$INSTALL_DIR/woodpecker.new"

APP_PORT="$(grep -E '^APP_PORT=' "$INSTALL_DIR/.env" 2>/dev/null | tail -n1 | cut -d= -f2- | tr -d "\"'" || true)"
APP_PORT="${APP_PORT:-8080}"

say "重启 $SERVICE ..."
systemctl stop "$SERVICE"
mv "$INSTALL_DIR/woodpecker.new" "$INSTALL_DIR/woodpecker"
chown woodpecker:woodpecker "$INSTALL_DIR/woodpecker"
chmod 750 "$INSTALL_DIR/woodpecker"
systemctl start "$SERVICE"

say "等待健康检查（最多 120 秒，迁移可能耗时）..."
READY=0
for i in $(seq 1 60); do
  if curl -fsS -m 3 "http://127.0.0.1:${APP_PORT}/api/v1/healthz" >/dev/null 2>&1 \
    && curl -fsS -m 5 "http://127.0.0.1:${APP_PORT}/api/v1/readyz" >/dev/null 2>&1; then
    READY=1
    say "healthz + readyz 就绪（第 $i 次检查）"
    break
  fi
  if ! systemctl is-active --quiet "$SERVICE"; then
    break
  fi
  sleep 2
done

if [[ "$READY" -ne 1 ]]; then
  journalctl -u "$SERVICE" -n 60 --no-pager -o cat || true
  if journalctl -u "$SERVICE" --since '3 minutes ago' --no-pager -o cat 2>/dev/null | grep -q '首次启动引导失败'; then
    warn "检测到首次启动引导失败。已有用户的升级库可在 $ENV_FILE 设置 BOOTSTRAP_MODE=disabled 后重启；"
    warn "如需补齐 platform 管理员，请按新版本文档使用 adminctl/引导流程，不要让脚本自动创建账号。"
  fi
  die "服务未通过健康检查。旧二进制备份：$BINARY_BACKUP（数据库迁移不会自动回滚）"
fi

echo -n "[deploy] readyz: "
curl -fsS -m 5 "http://127.0.0.1:${APP_PORT}/api/v1/readyz"; echo
say "部署完成：commit=$COMMIT"
say "binary_sha256=$(sha256sum "$INSTALL_DIR/woodpecker" | awk '{print $1}')"
say "frontend=$FRONTEND_ASSET"
say "旧二进制：$BINARY_BACKUP"
