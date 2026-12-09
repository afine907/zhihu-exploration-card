# 部署到阿里云 104 服务器（当前唯一部署目标）

> 自 2026-12 起，本项目**只部署到阿里云服务器 `47.253.141.104`**，使用 Docker Compose 三容器形态。
> 腾讯云 CloudBase 方案见 [cloudbase-deploy.md](cloudbase-deploy.md)，已停用，仅作历史参考。

- 线上地址：**http://47.253.141.104:8088**
- 服务器目录：`/opt/zhihu-exploration-card/`
- 编排文件：`deploy/compose.yaml`（db + api + web）
- 数据：PostgreSQL 具名卷 `zhihu-exploration-card_pgdata`

## 1. 拓扑

```
浏览器 ── http://47.253.141.104:8088 ──▶ web (nginx, 0.0.0.0:8088→80)
                                            │ /api/、/readyz 反向代理
                                            ▼
                                         api (Go, 容器网络 api:8080；宿主 127.0.0.1:18080 仅调试)
                                            ▼
                                         db (postgres:16-alpine, 卷 pgdata；宿主 127.0.0.1:55432 仅调试)
```

只有 web 的 8088 对公网开放；api 与 db 的宿主机端口只绑 `127.0.0.1`。

## 2. 服务器前提

- Aliyun Linux 3、x86_64、2 vCPU / 1.8 GiB 内存（与同机其他容器共享，注意资源上限）
- Docker ≥ 26、Docker Compose v2
- 阿里云安全组入方向放行 **TCP 8088**（主机本身无 firewalld/ufw）
- 服务器已有 `postgres:16-alpine` 镜像；业务镜像在**本机构建后传输**，不在服务器上构建

## 3. 服务端配置

`/opt/zhihu-exploration-card/.env`（权限 `600`，不入库）：

```ini
POSTGRES_USER=ec
POSTGRES_PASSWORD=<openssl rand -hex 24；必须是 hex，避免 @ : / ? # % 破坏 DATABASE_URL>
POSTGRES_DB=exploration

PG_HOST_PORT=55432          # 仅 127.0.0.1
API_HOST_PORT=18080         # 仅 127.0.0.1；8080 已被同机 searxng 占用
WEB_HOST_PORT=8088
WEB_BIND=0.0.0.0

FIXED_NOW=2026-12-04T10:00:00+08:00   # 演示固定时钟，见第 6 节
SEED=true
COOKIE_SECURE=false         # 纯 HTTP 必须 false，否则浏览器丢弃会话 Cookie
ALLOWED_ORIGINS=http://47.253.141.104:8088
APP_ENV=production

GOPROXY=https://goproxy.cn,direct
PG_SHARED_BUFFERS=64MB      # 小内存宿主机下调
PG_MAX_CONNECTIONS=50

ZHIHU_OAUTH_APP_KEY=        # 留空 = 不启用知乎登录
```

注意：`.env` 请在服务器上用 heredoc/printf 直接生成，避免从 Windows 复制带入 CRLF
（会导致端口值变成 `8088\r` 之类的隐蔽故障）。

## 4. 首次部署

本机构建（基础镜像已在本地缓存；web 镜像需要 `nginx:1.27-alpine`）：

```bash
cd /path/to/zhihu-exploration-card
docker compose -f deploy/compose.yaml build api web
docker save zhihu-exploration-card-api:local zhihu-exploration-card-web:local \
  | gzip > /tmp/zhihu-images.tar.gz
scp -i ~/.ssh/aliyun_104.pem /tmp/zhihu-images.tar.gz deploy/compose.yaml \
  root@47.253.141.104:/root/
```

服务器导入并启动：

```bash
mkdir -p /opt/zhihu-exploration-card
mv /root/compose.yaml /opt/zhihu-exploration-card/compose.yaml
cd /opt/zhihu-exploration-card
# 在此生成 .env（见第 3 节）
docker load -i /root/zhihu-images.tar.gz && rm -f /root/zhihu-images.tar.gz
docker compose -f compose.yaml up -d --no-build
docker compose -f compose.yaml ps
```

服务器上的 compose 仍保留 `build:` 段（构建上下文不在服务器），因此**之后所有 up 都要带
`--no-build`**，也不要执行 `docker compose pull`（会尝试拉取 `:local` 标签）。

## 5. 更新与回滚

```bash
# 本机
docker compose -f deploy/compose.yaml build api web
docker save zhihu-exploration-card-api:local zhihu-exploration-card-web:local \
  | gzip > /tmp/zhihu-images.tar.gz
scp -i ~/.ssh/aliyun_104.pem /tmp/zhihu-images.tar.gz root@47.253.141.104:/root/

# 服务器
cd /opt/zhihu-exploration-card
docker load -i /root/zhihu-images.tar.gz && rm -f /root/zhihu-images.tar.gz
docker compose -f compose.yaml up -d --no-build --force-recreate
```

**必须连带重建 web**：Nginx 的 `upstream api` 只在启动时解析一次；只重建 api 会让 nginx
继续指向旧容器 IP，表现为全站 `/api` 502。

回滚：重新传输上一版镜像后执行同样的 `up -d --no-build --force-recreate`。
`docker compose down` 不会删除数据卷，`down -v` 才会清空数据。

## 6. 种子与固定演示时钟

种子是 60 张双语插画预置卡：`NO.101–115`（刊号 01–15）、`NO.081–095`（刊号 16–30）与 `NO.201–230`（刊号 31–60）。
升级时 101–115 保留原卡 ID 与全部用户记录，只补写英文区块；81–95 与 201–230 整卡插入，当前预置池原地扩到 60。
首次从旧版升级时还会清理演示卡（`NO.039–061`）及其抽卡/阅读/收藏/投票/评论记录，
用户与会话保留。清理只认卡号区间，不会动区间外的卡。
`daily_pool` 的唯一键是 `(biz_date, card_id)`，但 seed 只补最近一期池；
若使用真实时钟，过了下一个 00:00 日切后不会生成新池，`/today` 回落到最近一期已发布的
预置池（仍可抽，但卡组不轮换）。

因此当前用 `FIXED_NOW=2026-12-04T10:00:00+08:00` 冻结业务日期，保证抽卡与阅读长期可用。
代价是连续天数、轨迹日期都停在 2026-12-04。要做真实每日轮换，需要改造种子/编排逻辑，
并同时调整 `uk_daily_pool_card` 与 `uk_draw_user_card` 约束（同一天可重抽的语义变化）。

### 刷表（替换预置内容）

旧卡清理不可逆，先备份再重建容器：

```bash
cd /opt/zhihu-exploration-card
mkdir -p /root/backup
docker compose -f compose.yaml exec -T db \
  pg_dump -U ec exploration | gzip > /root/backup/exploration-$(date +%F-%H%M).sql.gz

# 预检（可选）
docker compose -f compose.yaml exec -T db \
  psql -U ec -d exploration -c "SELECT card_no,status FROM cards ORDER BY card_no;"
```

然后按第 5 节传新镜像并执行 `up -d --no-build --force-recreate`；api 启动时自动补英文、
插入 81–95 与 201–230 并把池扩到 60。**api 与 web 必须一起重建**。回滚时先灌回备份，再重启上一版镜像
（旧版 loader 在 60 条池上会跳过池写入，但库里会残留新增卡，所以以恢复备份为准）。

## 7. 验证

服务器内：

```bash
curl -sf http://127.0.0.1:8088/healthz        # {"status":"up"}
curl -sf http://127.0.0.1:8088/readyz         # 经 nginx 转发到 API，含 DB 就绪
curl -s  http://127.0.0.1:18080/readyz        # 直连 API 交叉验证
docker compose -f /opt/zhihu-exploration-card/compose.yaml logs --tail=50 api
```

本机对外：

```bash
curl -s -o /dev/null -w '%{http_code}\n' http://47.253.141.104:8088/api/v1/auth/session  # 200
curl -s -o /dev/null -w '%{http_code}\n' http://47.253.141.104:8088/api/v1/today          # 401
bash scripts/e2e_smoke.sh http://47.253.141.104:8088                                     # 24 项全绿
```

浏览器验收：打开首页 →「先看看今日卡」应进入 `/today`；点「抽今日卡」应翻牌并更新剩余数。
注意纯 HTTP 属于非安全上下文，代码中的 ID 生成必须走 `src/api/client.ts` 的 `uuid()` 兜底，
不能直接调用 `crypto.randomUUID()`。

## 8. 运维

```bash
cd /opt/zhihu-exploration-card

docker compose -f compose.yaml ps                  # 健康状态
docker compose -f compose.yaml logs -f api web db  # 日志（json-file 轮转 10m × 3）
docker stats --no-stream                           # 资源占用

# 备份（建议加每日 cron）
mkdir -p /root/backup
docker exec zhihu-exploration-card-db-1 \
  pg_dump -U ec exploration | gzip > /root/backup/exploration-$(date +%F).sql.gz

# 只清理悬空镜像，不要 -a：宿主机 Docker 与同机其他服务共用
docker image prune -f
```

容器均设置 `restart: unless-stopped`，并通过健康检查门控启动顺序（db → api → web）。
内存偏紧时优先下调 `PG_SHARED_BUFFERS`（如 32MB）。

## 9. 已知边界

- 无 HTTPS：Cookie 非 Secure、流量明文，仅适合演示；上 HTTPS 时需同步改
  `COOKIE_SECURE=true` 与 `ALLOWED_ORIGINS=https://域名`。
- 知乎 OAuth 未启用：前台登录按钮会得到 503 JSON；启用需配置 `ZHIHU_OAUTH_APP_KEY`
  并在开放平台登记回调地址。届时注意 nginx `proxy_set_header Host $host` 会丢掉端口，
  需改用 `$http_host` 或显式 `ZHIHU_OAUTH_REDIRECT_URI`。
- 公开端口允许匿名创建游客与抽卡；会话/幂等表暂无定期清理，增长缓慢但长期需关注。
- 数据只存在单机具名卷中，无自动备份；`down -v` 会清空数据。
