# NB-4 AC-10 第二层隔离测试专用后端镜像（不构建 web/ 前端，严禁作为正式交付镜像 push）。
# 原理与 R1 E-01 Dockerfile.backend 一致：internal/web/dist/.gitkeep 满足 go:embed，
# /api/v1/* 与 /api/v1/metrics 均为后端接口，不依赖前端产物。
FROM golang:1.27-bookworm AS builder

ARG GOPROXY=https://goproxy.cn,direct
ARG GOSUMDB=sum.golang.org
ARG VERSION=nb4-obs-test
ENV GOPROXY=${GOPROXY} GOSUMDB=${GOSUMDB}

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY docs ./docs
COPY migrations ./migrations

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w \
    -X woodpecker/internal/handler.BuildVersion=${VERSION}" \
    -o /out/woodpecker ./cmd/server

FROM alpine:3.21

RUN addgroup -g 10001 woodpecker \
 && adduser -u 10001 -G woodpecker -D -H woodpecker \
 && apk add --no-cache ca-certificates tzdata wget

COPY --from=builder /out/woodpecker /usr/local/bin/woodpecker

RUN mkdir -p /data/uploads && chown -R woodpecker:woodpecker /data
USER woodpecker

WORKDIR /data
ENV UPLOAD_DIR=/data/uploads \
    APP_ENV=production

EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=3s --start-period=30s --retries=40 \
  CMD wget -qO- http://127.0.0.1:${APP_PORT:-8080}/api/v1/healthz >/dev/null 2>&1 || exit 1

ENTRYPOINT ["woodpecker"]
CMD ["--mode=api"]
