# ==============================================================================
# Woodpecker(啄木鸟)— AI 代码/技术文档知识库 · 开发工作流
#
# 跨平台：Windows / Linux / macOS 通用,只依赖 Go 与 GNU Make(命令全部走 go/git 工具链)
# ==============================================================================

SERVER_DIR := ./cmd/server
BIN        := bin/woodpecker$(shell go env GOEXE)
PKG        := ./...
COVER_OUT  := coverage.out
COVER_HTML := coverage.html
MODE       ?= all

# 构建信息：release/CI 可显式传 VERSION/COMMIT/BUILD_TIME。
VERSION    ?= $(shell git describe --tags --always --dirty)
COMMIT     ?= $(shell git rev-parse --short HEAD)
ifeq ($(strip $(VERSION)),)
VERSION := dev
endif
ifeq ($(strip $(COMMIT)),)
COMMIT := unknown
endif
ifeq ($(OS),Windows_NT)
BUILD_TIME ?= $(shell powershell -NoProfile -Command "[DateTime]::UtcNow.ToString('o')")
else
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
endif
BUILD_PKG  := woodpecker/internal/handler
LDFLAGS    := -s -w -X $(BUILD_PKG).BuildVersion=$(VERSION) -X $(BUILD_PKG).BuildCommit=$(COMMIT) -X $(BUILD_PKG).BuildTime=$(BUILD_TIME)

# 测试库配置：.env.test 提供 TEST_DSN（集成/探针测试专用库 woodpecker_test）。
# shell 已设置的 TEST_DSN（如 CI 注入）优先生效；文件缺失时回退测试代码内置 DSN。
-include .env.test
export TEST_DSN

# Apifox 接口文档同步(项目 ID 与冲突策略见 md/Apifox同步.md)
APIFOX_PROJECT ?= 9076931
DOCS_DIR       := docs
BACKUP_DIR     := bin/apifox-backup

.DEFAULT_GOAL := help
PYTHON ?= python3
MONITORING_COMPOSE := docker compose -f docker-compose.yml -f docker-compose.monitoring.yml
# 与 docker-compose.monitoring.yml 默认 prometheus.image 保持一致（官方 quay.io 源 + manifest digest）
PROMETHEUS_IMAGE ?= quay.io/prometheus/prometheus:v2.55.1@sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3

.PHONY: help run api worker build build-all test cover cover-html integration seed-dev fmt vet lint lint-fix tidy web-install web web-test web-e2e web-lint web-typecheck web-build api-docs api-check api-sync api-sync-overwrite api-backup docker-build docker-up docker-down monitoring-render monitoring-up monitoring-down monitoring-test clean

## ---- 帮助 ----
help:
	@-chcp 65001 >nul
	@echo Woodpecker 开发命令:
	@echo   make run MODE=all,api,worker   启动服务,默认 all
	@echo   make api                       仅启动 HTTP 服务
	@echo   make worker                    仅启动摄取 Worker
	@echo   make build                     编译到 bin/(自动带平台后缀)
	@echo   make build-all                 单二进制构建(内嵌前端产物,部署/发布用)
	@echo   make test                      全量单元测试
	@echo   make cover                     单测 + 语句覆盖率汇总
	@echo   make cover-html                生成 coverage.html 覆盖率详情
	@echo   make integration               集成测试(默认临时 SQLite,无需 PostgreSQL;TEST_DSN 可切 PG 对拍)
	@echo   make seed-dev                  开发库演示数据(账号/密码见 seed_dev.sql,幂等)
	@echo   make lint                      golangci-lint run(配置见 .golangci.yml)
	@echo   make lint-fix                  golangci-lint run --fix(含 gofmt/goimports 自动修复)
	@echo   make fmt                       golangci-lint fmt(格式化)
	@echo   make vet                       go vet ./...
	@echo   make tidy                      go mod tidy
	@echo   make api-docs                  swag init 生成 docs/swagger.json(OpenAPI 事实源)
	@echo   make api-check                 契约门禁:重生成 swagger 并校验 docs/docs.go 无漂移
	@echo   make api-sync                  生成 spec 并同步 Apifox(ignore：只新增,不动已有接口)
	@echo   make api-sync-overwrite        生成 spec 并全量覆盖 Apifox(接口定义变更后用)
	@echo   make api-backup                导出 Apifox 项目完整快照到 $(BACKUP_DIR)/
	@echo   make docker-build              构建生产镜像(server + web)
	@echo   make docker-up                 生产编排启动(需先配置 .env,见 deploy/.env.production.example)
	@echo   make docker-down               停止生产编排
	@echo   make monitoring-render         检查 Grafana 密码并渲染 Alertmanager 配置到 .runtime/monitoring(0700/0600)
	@echo   make monitoring-up             渲染配置后启动 Prometheus + Alertmanager + Grafana(默认仅绑 127.0.0.1)
	@echo   make monitoring-down           停止 Prometheus + Alertmanager + Grafana
	@echo   make monitoring-test           运行渲染脚本单测与 promtool check config/rules + test rules
	@echo   make web-install               前端安装依赖(npm ci)
	@echo   make web                       前端开发服务器(Vite,5173,/api 代理 8080)
	@echo   make web-test                  前端单元测试(vitest)
	@echo   make web-lint                  前端 ESLint
	@echo   make web-typecheck             前端 TypeScript 类型检查
	@echo   make web-build                 前端生产构建(web/dist)
	@echo   make web-e2e                   前端 e2e 五步冒烟(需后端 8080 与 E2E_PASSWORD)
	@echo   make clean                     清理所有编译与运行生成的文件(bin/覆盖率/data/日志等)
	@-chcp 936 >nul

## ---- 运行 ----
run:
	go run $(SERVER_DIR) --mode=$(MODE)

api:
	go run $(SERVER_DIR) --mode=api

worker:
	go run $(SERVER_DIR) --mode=worker

## ---- 构建 ----
build:
	@-chcp 65001 >nul
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) $(SERVER_DIR)
	@echo 已生成 $(BIN)
	@-chcp 936 >nul

# 单二进制构建（含内嵌前端）：前端构建 → 拷贝 dist → 后端编译。
# 裸机部署（scripts/deploy）与 Docker 镜像均走此链路；仅后端开发用 build 即可。
build-all: web-build
	go run scripts/embed_web.go
	@$(MAKE) build

## ---- 测试 ----
test:
	go test -count=1 $(PKG)

cover:
	go test -count=1 $(PKG) -coverprofile=$(COVER_OUT)
	go tool cover -func=$(COVER_OUT)

cover-html:
	@-chcp 65001 >nul
	go test -count=1 $(PKG) -coverprofile=$(COVER_OUT)
	go tool cover -html=$(COVER_OUT) -o $(COVER_HTML)
	@echo 已生成 $(COVER_HTML)
	@-chcp 936 >nul

# 集成测试默认使用临时 SQLite（internal/testdb.Open），无需 PostgreSQL；
# TEST_DSN 非空时切回旧 PostgreSQL 路径（手工对拍，见 .env.test）。
# -p 1：多包串行，避免同时创建临时库造成资源峰值。
integration:
	go test -count=1 -p 1 -tags=integration ./...

## ---- 种子数据(migrations/seed/) ----
# seed-dev 预置各角色演示账号（密码以 seed_dev.sql 注释为准），仅用于开发库。
# 生产不提供种子账号：首次初始化走 BOOTSTRAP_MODE=env / web，兜底用 cmd/adminctl bootstrap
#（固定的 root/root 生产种子已删除）。
# 脚本幂等：先跑迁移，再单事务执行种子 SQL，唯一键冲突自动跳过。
seed-dev:
	@-chcp 65001 >nul
	go run scripts/seed.go dev
	@-chcp 936 >nul

## ---- 代码质量 ----
fmt:
	golangci-lint fmt

vet:
	go vet $(PKG)

lint:
	golangci-lint run

lint-fix:
	golangci-lint run --fix

tidy:
	go mod tidy

## docker部署
docker-build:
	@-chcp 65001 >nul
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg BUILD_TIME=$(BUILD_TIME) -t woodpecker-server:latest .
	docker build -t woodpecker-web:latest ./web
	@echo 已构建 woodpecker-server / woodpecker-web 镜像（server 版本 $(VERSION)）
	@-chcp 936 >nul

docker-up:
	@-chcp 65001 >nul
	docker compose up -d --build
	@echo 已启动；访问入口 http://localhost:$${WEB_PORT:-80}（见 docker-compose.yml 头部说明）
	@-chcp 936 >nul

docker-down:
	docker compose down

## 可选监控栈：Prometheus（唯一告警求值）+ Alertmanager（外发）+ Grafana（看板），独立 compose 文件
# 前置条件：GRAFANA_ADMIN_PASSWORD 非空且非 CHANGE_ME；ALERT_WEBHOOK_URL 已配置，或显式 ALERT_WEBHOOK_DISABLED=1。
# 渲染失败时 make 在此中止，不会执行 docker compose up（避免拉起永远发不出告警的半成品栈）。
monitoring-render:
	$(PYTHON) scripts/deploy/render_alertmanager_config.py --check-grafana-password

monitoring-up: monitoring-render
	$(MONITORING_COMPOSE) up -d prometheus alertmanager grafana
	@echo 已启动监控栈（宿主机端口默认仅绑定 127.0.0.1，远程访问优先使用 SSH 隧道）：
	@echo   Prometheus:   http://127.0.0.1:$${PROMETHEUS_PORT:-9090}
	@echo   Alertmanager: http://127.0.0.1:$${ALERTMANAGER_PORT:-9093}
	@echo   Grafana:      http://127.0.0.1:$${GRAFANA_PORT:-3000}

monitoring-down:
	$(MONITORING_COMPOSE) stop prometheus alertmanager grafana

# 离线规则/配置校验与渲染单测：任一命令失败即非零退出，不重试、不忽略失败。
monitoring-test:
	$(PYTHON) -m unittest discover -s scripts/deploy -p "test_render_alertmanager_config.py" -v
	docker run --rm --entrypoint promtool -v "$(CURDIR)/deploy/monitoring:/mnt:ro" -v "$(CURDIR)/deploy/monitoring/alerts.yml:/etc/prometheus/alerts.yml:ro" $(PROMETHEUS_IMAGE) check config /mnt/prometheus.yml
	docker run --rm --entrypoint promtool -v "$(CURDIR)/deploy/monitoring:/mnt:ro" $(PROMETHEUS_IMAGE) check rules /mnt/alerts.yml
	docker run --rm --entrypoint promtool -v "$(CURDIR)/deploy/monitoring:/mnt:ro" $(PROMETHEUS_IMAGE) test rules /mnt/alerts_test.yml

## ---- 前端(web/,Node 22+)----

web-install:
	cd web && npm ci

# Vite dev server：/api 经代理转发 localhost:8080(SSE 直通),需后端先启动
web:
	cd web && npm run dev

web-test:
	cd web && npm run test

web-lint:
	cd web && npm run lint

web-typecheck:
	cd web && npm run typecheck

web-build:
	cd web && npm run build

# e2e 五步冒烟(登录→建库→上传→搜索→聊天)：需后端 :8080 先启动；
# 凭证经环境变量注入(不进仓库)：E2E_USERNAME(默认 root) / E2E_PASSWORD
web-e2e:
	cd web && npm run test:e2e

## ---- 清理 ----
clean:
	go clean -testcache
	python scripts/clean_artifacts.py

## ---- 接口文档(Apifox 同步,详见 md/Apifox同步.md)----

# 从 handler swaggo 注解生成 OpenAPI spec(docs/swagger.json 是接口契约的单一事实源)
api-docs:
	@-chcp 65001 >nul
	swag init -g cmd/server/main.go -o $(DOCS_DIR) --parseInternal
	@echo 已生成 $(DOCS_DIR)/swagger.json
	@-chcp 936 >nul

# 契约门禁（阶段一）：重生成后 docs/docs.go 必须与注解一致（docs.go 已入库，swagger.json 被
# ignore——以 docs.go 的 diff 作为漂移信号）。前端产物（openapi.json/schema.d.ts）由 CI web
# 任务跑 gen:api 后同样 diff 校验。
api-check: api-docs
	@-chcp 65001 >nul
	@git diff --exit-code -- docs/docs.go
	@echo swagger 与注解一致
	@-chcp 936 >nul

# 日常同步：只把新增接口导入 Apifox,已有接口(含云端精修的描述/示例)一律不动。
# 适合「新增接口」场景；修改已有接口后请用 api-sync-overwrite。
api-sync: api-docs
	python scripts/apifox_sync.py ignore

# 全量刷新：以 docs/swagger.json 为准覆盖 Apifox 同名接口(云端描述/示例会被 spec 取代)。
# 使用前提：接口的 swaggo 注解已维护完整(描述/参数/错误码),否则先补注解再跑。
api-sync-overwrite: api-docs
	python scripts/apifox_sync.py overwrite

# 导出 Apifox 项目完整快照(Apifox 格式,可整体导回恢复),修改前先备份。
api-backup:
	python scripts/apifox_sync.py backup
