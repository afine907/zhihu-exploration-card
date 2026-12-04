# 后端镜像：多阶段构建，产物为静态链接的单二进制。
#
# 构建：
#   docker build -f deploy/server.Dockerfile -t zhihu-exploration-card-api:latest .
# 说明：
#   - 构建阶段用 GOPROXY 显式指定国内镜像。默认的 proxy.golang.org 在本机网络下不可达，
#     若用默认值，构建会卡在拉包而不是给出明确错误。
#   - 运行阶段只带 ca-certificates 与 tzdata：业务要按 Asia/Shanghai 04:00 日切，
#     缺 tzdata 会退化成固定 +08:00（代码里有兜底，但生产应装上真库）。

FROM golang:1.22-alpine AS build

ARG GOPROXY=https://goproxy.cn,direct
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOPROXY=${GOPROXY} \
    GOTOOLCHAIN=local

WORKDIR /src

# 先只拷依赖清单，让依赖层可被缓存：改业务代码不必重新下载模块。
COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./

# -trimpath 去掉本地绝对路径；-ldflags "-s -w" 去掉符号表与调试信息。
# 版本信息通过 build-arg 注入，便于线上定位是哪个提交。
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN go build -trimpath -ldflags "-s -w \
      -X main.version=${VERSION} \
      -X main.commit=${COMMIT} \
      -X main.buildTime=${BUILD_TIME}" \
    -o /out/api ./cmd/api

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata wget && \
    addgroup -g 10001 -S app && \
    adduser -u 10001 -S app -G app

WORKDIR /app

COPY --from=build /out/api /app/api

# 非 root 运行：容器被攻破时降低影响面。
USER 10001:10001

ENV TZ=Asia/Shanghai \
    LISTEN_ADDR=0.0.0.0:8080 \
    STORAGE=postgres

EXPOSE 8080

# 存活探针走 /healthz（不碰依赖）；就绪探针由编排层打 /readyz。
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/api"]
