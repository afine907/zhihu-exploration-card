# 前端镜像：Node 构建静态产物 → Nginx 托管。
#
# 构建上下文是仓库根目录（不是 web/），这样 nginx.conf 和 web/ 源码
# 都在同一上下文里，不会被 COPY 到上下文之外的路径卡住：
#   docker build -f deploy/web.Dockerfile -t zhihu-exploration-card-web:latest .
#
# 为什么用 Nginx 而不是让 Go 一并托管：
#   - 静态资源压缩、缓存头、Range 由 Nginx 处理更成熟
#   - 前端可独立扩缩容与回滚，不必连带后端发版
#   - Go 侧仍保留同源托管能力（WEB_DIR）；CloudBase 单容器方案见 deploy/Dockerfile

FROM node:20-alpine AS build

WORKDIR /app

# 依赖层单独缓存：只改源码时不重新 npm ci
COPY web/package.json web/package-lock.json ./
# 国内网络可用 --build-arg NPM_REGISTRY=https://registry.npmmirror.com 加速
ARG NPM_REGISTRY=https://registry.npmjs.org
RUN npm config set registry "${NPM_REGISTRY}" && npm ci --no-audit --no-fund

COPY web/ ./
# 类型检查与构建一步完成（package.json 的 build 脚本已包含 tsc -b）
RUN npm run build

FROM nginx:1.27-alpine

# 用非默认配置：SPA 回退 + API 反向代理 + 静态资源缓存策略
COPY --from=build /app/dist /usr/share/nginx/html
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1/healthz || exit 1
