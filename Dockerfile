# ---- 单镜像部署（CloudBase 云托管 / 任意容器平台）----
#
# 与 deploy/server.Dockerfile + deploy/web.Dockerfile 的区别：
#   - 那两个是「API 与 Nginx 分容器」的本机编排形态，适合 docker compose；
#   - 这个是「前端产物 + Go 二进制同进程」的单容器形态，专为云托管设计：
#     前端 client.ts 的 BASE 固定为相对路径 /api/v1，同源托管后
#     不需要 Nginx 反代、不需要 CORS、不需要在构建期注入任何域名。
#
# 构建（上下文必须是仓库根目录）：
#   docker build -f deploy/Dockerfile -t zhihu-exploration-card:latest .
# 运行：
#   docker run --rm -p 8080:8080 -e STORAGE=sqlite zhihu-exploration-card:latest
#
# 云托管要求：镜像 amd64、容器监听端口与 --port 一致（默认 8080）。

# ---------- 1. 前端静态产物 ----------
FROM node:20-alpine AS web

WORKDIR /src/web

# 依赖层单独缓存：只改源码时不会重新 npm ci。
# 国内网络可用 --build-arg NPM_REGISTRY=https://registry.npmmirror.com 加速。
ARG NPM_REGISTRY=https://registry.npmjs.org
COPY web/package.json web/package-lock.json ./
RUN npm config set registry "${NPM_REGISTRY}" && npm ci --no-audit --no-fund

COPY web/ ./
# package.json 的 build 已包含 tsc -b，类型错误会在构建期暴露。
RUN npm run build

# ---------- 2. 后端二进制 ----------
FROM golang:1.22-alpine AS api

ARG GOPROXY=https://goproxy.cn,direct
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOPROXY=${GOPROXY} \
    GOTOOLCHAIN=local

WORKDIR /src

COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN go build -trimpath -ldflags "-s -w \
      -X main.version=${VERSION} \
      -X main.commit=${COMMIT} \
      -X main.buildTime=${BUILD_TIME}" \
    -o /out/api ./cmd/api

# ---------- 3. 运行时 ----------
FROM alpine:3.20

# ca-certificates：访问 CloudBase PostgreSQL / 外部 HTTPS；
# tzdata：业务按 Asia/Shanghai 04:00 日切，缺库会退化成固定 +08:00；
# wget：容器内健康检查用。
RUN apk add --no-cache ca-certificates tzdata wget && \
    addgroup -g 10001 -S app && \
    adduser -u 10001 -S app -G app

WORKDIR /app

COPY --from=api /out/api /app/api
COPY --from=web /src/web/dist /app/web

# 非 root 运行：容器被攻破时降低影响面。
USER 10001:10001

# PORT 是云托管/多数 PaaS 注入的约定变量；本地不传则用 8080。
ENV TZ=Asia/Shanghai \
    PORT=8080 \
    STORAGE=postgres \
    WEB_DIR=/app/web \
    APP_ENV=production

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=15s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" || exit 1

# 用 sh -c + exec 承接 PORT 变量，同时保证 PID 1 就是 api（信号能直达，
# SIGTERM 触发的优雅停机才生效）。
CMD ["sh", "-c", "exec /app/api -addr 0.0.0.0:${PORT}"]
