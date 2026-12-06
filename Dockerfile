# Woodpecker 后端镜像（api 与 worker 共用，--mode 区分）。
# 构建上下文 = 仓库根目录：docker build -t woodpecker-server .
#
# go-git（纯 Go Git 实现）+ CGO_ENABLED=0：无 cgo 依赖，产出静态二进制；
# go-enry 无 oniguruma 时自动降级纯 Go 语言检测。
# 前端产物内嵌进二进制（internal/web/dist）：与裸机部署（scripts/deploy）同一条
# build-all 链路；分离托管场景仍可用 web/Dockerfile 镜像 + nginx 模板。
# ---- 前端构建（内嵌进二进制）----
# 必须先于引用它的 builder 声明，否则 BuildKit 会把前向 COPY --from 判为循环依赖。
FROM node:22-alpine AS web-builder
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ .
RUN npm run build

FROM golang:1.27-bookworm AS builder

# ---- 后端构建 ----
# 模块代理与校验库：goproxy.cn（阿里云镜像曾出现缓存损坏的 zip 包，实测 goproxy.cn 可靠）
ARG GOPROXY=https://goproxy.cn,direct
ARG GOSUMDB=sum.golang.org
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
ENV GOPROXY=${GOPROXY} GOSUMDB=${GOSUMDB}

WORKDIR /src
# 依赖层缓存：先拷贝 go.mod/go.sum 下载依赖，再拷贝源码
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY docs ./docs
COPY migrations ./migrations
# 内嵌前端产物（覆盖 internal/web/dist 的 .gitkeep 占位）
COPY --from=web-builder /web/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w \
    -X woodpecker/internal/handler.BuildVersion=${VERSION} \
    -X woodpecker/internal/handler.BuildCommit=${COMMIT} \
    -X woodpecker/internal/handler.BuildTime=${BUILD_TIME}" \
    -o /out/woodpecker ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w" \
    -o /out/adminctl ./cmd/adminctl

# 运行镜像：alpine + CA 证书（模型 API / Git HTTPS 需要）+ tzdata（中文时间显示）
FROM alpine:3.21

RUN addgroup -g 10001 woodpecker \
 && adduser -u 10001 -G woodpecker -D -H woodpecker \
 && apk add --no-cache ca-certificates tzdata wget

COPY --from=builder /out/woodpecker /usr/local/bin/woodpecker
COPY --from=builder /out/adminctl /usr/local/bin/adminctl

# 上传/staging 目录（api 与 worker 必须挂同一卷）
RUN mkdir -p /data/uploads && chown -R woodpecker:woodpecker /data
USER woodpecker

WORKDIR /data
ENV UPLOAD_DIR=/data/uploads \
    APP_ENV=production

EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:${APP_PORT:-8080}/api/v1/healthz >/dev/null 2>&1 || exit 1

ENTRYPOINT ["woodpecker"]
CMD ["--mode=all"]
