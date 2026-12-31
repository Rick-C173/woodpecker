#!/usr/bin/env bash
# Ubuntu 24.04 (noble) 宿主机 Docker Engine + compose 插件最小安装脚本（E-01 测试机基线）。
# 安全约束：
#   - 不触碰 ssh/sshd/openssh-server、不修改 UFW 默认策略、不动 /root/.ssh、不删 swap；
#   - 校验 Docker 官方 GPG 主密钥指纹 9DC858229FC7DD38854AE2D88D81803C0EBFCD88；
#   - /etc/docker/daemon.json 配置 json-file 日志滚动（默认 10m × 3）与可选 registry-mirrors；
#   - 默认使用阿里云 docker-ce 镜像源（国内云机直连 download.docker.com 常被重置），可用 DOCKER_APT_BASE 覆盖为官方源。
set -euo pipefail

if [[ "${EUID}" -ne 0 ]]; then
  echo "请用 root 运行：sudo bash $0" >&2
  exit 2
fi
. /etc/os-release
if [[ "${ID}" != "ubuntu" || "${VERSION_ID}" != "24.04" ]]; then
  echo "拒绝：本脚本仅面向 Ubuntu 24.04，当前为 ${ID} ${VERSION_ID}" >&2
  exit 2
fi

DOCKER_APT_BASE="${DOCKER_APT_BASE:-https://mirrors.aliyun.com/docker-ce/linux/ubuntu}"
DOCKER_GPG_URL="${DOCKER_GPG_URL:-https://mirrors.aliyun.com/docker-ce/linux/ubuntu/gpg}"
LOG_MAX_SIZE="${LOG_MAX_SIZE:-10m}"
LOG_MAX_FILE="${LOG_MAX_FILE:-3}"
REGISTRY_MIRRORS_JSON="${REGISTRY_MIRRORS_JSON:-[]}"

export DEBIAN_FRONTEND=noninteractive
install -m 0755 -d /etc/apt/keyrings
curl --noproxy '*' -fsSL -m 30 "${DOCKER_GPG_URL}" -o /etc/apt/keyrings/docker.asc
chmod 0644 /etc/apt/keyrings/docker.asc

fp="$(gpg --batch --show-keys --with-colons /etc/apt/keyrings/docker.asc | awk -F: '$1=="fpr"{print $10; exit}')"
if [[ "${fp}" != "9DC858229FC7DD38854AE2D88D81803C0EBFCD88" ]]; then
  echo "拒绝：Docker GPG 指纹异常：${fp}" >&2
  exit 3
fi

cat > /etc/apt/sources.list.d/docker.list <<EOF
deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] ${DOCKER_APT_BASE} noble stable
EOF

# 安装前模拟，确认不会移除 openssh-server / ssh / systemd。
apt-get update
apt-get -s install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin > /tmp/e01-docker-apt-sim.txt
if grep -qE '^Remv (openssh-server|openssh-client|ssh|systemd)\b' /tmp/e01-docker-apt-sim.txt; then
  echo "拒绝：apt 模拟安装会移除 ssh/systemd 包" >&2
  exit 4
fi
rm -f /tmp/e01-docker-apt-sim.txt

apt-get install -y --no-install-recommends docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

mkdir -p /etc/docker
python3 - "$LOG_MAX_SIZE" "$LOG_MAX_FILE" "$REGISTRY_MIRRORS_JSON" <<'PY'
import json, sys
size, files, mirrors = sys.argv[1], sys.argv[2], json.loads(sys.argv[3])
cfg = {
    "log-driver": "json-file",
    "log-opts": {"max-size": size, "max-file": files},
    "registry-mirrors": mirrors,
}
with open("/etc/docker/daemon.json", "w", encoding="utf-8") as f:
    json.dump(cfg, f, ensure_ascii=False, indent=2)
    f.write("\n")
PY
chmod 0644 /etc/docker/daemon.json

systemctl enable docker.service containerd.service
systemctl restart docker.service
systemctl is-active docker.service
docker version
docker compose version
docker run --rm hello-world
