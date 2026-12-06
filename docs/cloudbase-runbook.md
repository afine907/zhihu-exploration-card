# CloudBase 云托管部署手册（当前标准流程）

> 本文件是**国内访问入口**的部署标准，后续发版一律走这里。
> 海外/兜底仍部署在阿里云 104，见 [aliyun-deploy.md](aliyun-deploy.md)。
> 历史方案与踩坑背景见 [cloudbase-deploy.md](cloudbase-deploy.md)。

- 环境：`flying-locust-d6gfrebk282e111e0`（ap-shanghai，个人版）
- 服务：`zhihu-exploration-card`
- 入口：`https://zhihu-exploration-card-360818-10-1550628308.sh.run.tcloudbase.com`
- 数据库：Neon 免费版（`ap-southeast-1` 新加坡）

## 1. 架构

```
浏览器 ──HTTPS──▶ 云托管容器（单镜像）
                    ├─ Go API  :8080  /api/v1/*
                    └─ 前端 dist 同进程托管（WEB_DIR=/app/web，SPA 回退）
                          │
                          └──TLS──▶ Neon PostgreSQL（新加坡）
```

为什么是单容器：`web/src/api/client.ts` 的 `BASE` 固定为相对路径 `/api/v1`。
同源托管后不需要 Nginx 反代、不需要 CORS、也不需要第三方 Cookie，
根目录 `Dockerfile` 已经把「前端产物 + Go 二进制」打进同一个镜像。

**不要**拆成「静态托管 + 独立 API」：默认域名不同源，会引入 CORS、`SameSite=None`
和混合内容问题，等于给演示加风险。

## 2. 前置条件

| 项 | 要求 |
|---|---|
| 环境 | 个人版（体验版开不了云托管）；云托管资源已点「开通」 |
| 本地 | Node ≥ 18、`tcb`、`neon`、`python`、`bash` |
| 仓库 | 根目录有 `Dockerfile`（云托管只认 `--source` 根目录这一份） |
| 密钥 | `deploy/.env.cloudbase`（含 DSN，已 gitignore） |

## 3. 首次准备（只做一次）

```bash
# 1) 安装 CLI。注意必须用官方源：淘宝镜像缺 @neon/config 的版本会报 ETARGET
npm i -g @cloudbase/cli --registry=https://registry.npmjs.org
npm i -g neon@latest    --registry=https://registry.npmjs.org

# 2) 登录 CloudBase（会打开浏览器）
tcb login

# 3) 拉取 Neon 连接串到 .env.local（不打印、不入库）
neon env pull --project-id <neon-project-id> --branch production

# 4) 准备部署配置
cp deploy/.env.cloudbase.example deploy/.env.cloudbase
# 必填：DATABASE_URL（用 .env.local 里的 DATABASE_URL_UNPOOLED）、ALLOWED_ORIGINS
```

`deploy/.env.cloudbase` 的完整模板见第 8 节。

> 为什么用 **UNPOOLED** 端点：Neon 的池化端点是 PgBouncer 事务模式，
> 会破坏 pgx 的预处理语句缓存；直连端点更稳。应用自带连接池，不需要再用外部池。

## 4. 每次部署（核心流程）

```bash
# Windows Git Bash 必加：否则 /app/web 会被 MSYS 转成 C:/Program Files/Git/app/web，
# 首页会 404（静态目录失效）。macOS / Linux 可省略。
export MSYS_NO_PATHCONV=1

set -a; . deploy/.env.cloudbase; set +a

ENV_JSON=$(python - <<'PY'
import json, os
keys = ["STORAGE", "DATABASE_URL", "REQUEST_TIMEOUT", "PG_MAX_OPEN", "PG_MAX_IDLE",
        "PG_CONN_MAX_LIFE", "APP_ENV", "ALLOWED_ORIGINS", "COOKIE_SECURE",
        "SEED", "TZ", "WEB_DIR", "PORT"]
print(json.dumps({k: os.environ[k] for k in keys if os.environ.get(k)}, ensure_ascii=False))
PY
)

printf '\n' | tcb cloudrun deploy \
  -e "$TCB_ENV_ID" -s "$SERVICE_NAME" \
  --source . --port "$PORT" \
  --env-params "$ENV_JSON" \
  --force --wait --min-num 1 --max-num 2
```

四条必须知道的行为：

1. **`--env-params` 是整包覆盖**，不是按 key 合并。只改一个变量也必须把全部变量带上，
   否则没写的会被清空（`APP_ENV=production` 下清掉 `ALLOWED_ORIGINS` 会让所有写接口 403）。
2. **`printf '\n'` 不能省**：CLI 会弹「是否灰度发布」的选择题，非交互环境会直接退出，
   看起来像成功但什么都没部署。
3. **退出码不可信**：`tcb cloudrun deploy` 失败时也可能返回 0，必须看输出里的
   `✔ Deployment successful`。
4. 云托管只认仓库根目录的 `Dockerfile`；`deploy/` 下的那份是 compose 用的，不要改错。

## 5. 验收

```bash
D=https://zhihu-exploration-card-360818-10-1550628308.sh.run.tcloudbase.com

curl -s -o /dev/null -w "healthz=%{http_code}\n" "$D/healthz"
curl -s -o /dev/null -w "readyz=%{http_code}\n"  "$D/readyz"     # 含数据库连通性
bash scripts/e2e_smoke.sh "$D"                                   # 期望 39 项全绿
```

`/readyz` 是数据库的真实探针：它 200 就说明 Neon 连上了、迁移跑过了。

部署记录与日志：

```bash
tcb cloudrun record list -e "$TCB_ENV_ID" -s "$SERVICE_NAME"     # 看 009/010 的状态
tcb cloudrun logs build    -e "$TCB_ENV_ID" -s "$SERVICE_NAME"   # 构建日志
tcb cloudrun logs process  --env-id "$TCB_ENV_ID" --run-id <RunId>  # 编排日志
```

> 注意：**云托管默认不投递容器 stdout**，`logs process` 只能看到编排事件
> （探针失败之类），看不到应用自己的日志。

## 6. 常见变更

| 场景 | 做法 |
|---|---|
| 改业务代码 | 重跑第 4 节命令 |
| 只改环境变量 | 同样重跑第 4 节（整包覆盖） |
| 换数据库 | 只改 `deploy/.env.cloudbase` 的 `DATABASE_URL` |
| 调整实例规格/副本 | 控制台「服务设置」，或改 `--min-num/--max-num` |
| 回滚 | `tcb cloudrun traffic rollback -e <env> -s <svc>`，或重新部署旧构建 |
| 刷表（换默认预置内容） | 见第 11 节：先备份，再重跑第 4 节；启动时自动清理旧卡并种 15 张插画卡 |
| 看某次构建镜像 | `tcb cloudrun record list` 取 BuildId/RunId |

**部署不会丢数据**：数据在 Neon，容器是无状态的。可以随时重发。

## 7. 排错对照表（全部是本次实测踩过的）

| 现象 | 原因 | 处理 |
|---|---|---|
| `[CreateCloudRunServer] 云托管资源未开通` | 体验版是预付费，或没点开通 | 升级个人版 + 控制台点「云托管 → 开通」 |
| 部署状态 `deploy_failed`，探针 `connection refused` | 容器进程启动即退出（多半是连不上库） | 见下面「看不到日志」一行 |
| 看不到应用日志 | 云托管不投递 stdout | 临时加 `STARTUP_DIAG=1`，把错误经 HTTP 吐出（见 `cloudbase-deploy.md`） |
| 500，日志 `context deadline exceeded` | `REQUEST_TIMEOUT` 默认 3s，跨境首查 2~3s | 设 `REQUEST_TIMEOUT=10s` |
| 500，日志 `dial tcp ... i/o timeout` | 网络到不了数据库 | 确认用的是 Neon 公网端点，不是 CloudBase 微型 PG |
| 启动报 `host=127.0.0.1 user=postgres database=` | `DATABASE_URL` 没被读到（默认值兜底） | 检查 `.env` 里 DSN 是否**加了双引号**——含 `&` 的值不加引号会被 shell 截断 |
| 首页 404 但 `/healthz` 正常 | `WEB_DIR` 变成了 `C:/Program Files/Git/app/web` | Windows Git Bash 会转换路径，命令前加 `export MSYS_NO_PATHCONV=1` |
| 写接口 403 / `40301` | `APP_ENV=production` 但 `ALLOWED_ORIGINS` 与访问域名不一致 | 填服务默认域名（`https://` 开头，不带尾斜杠） |
| 登录后刷新掉登录 | `COOKIE_SECURE` 不是 true | 设为 `true`（默认域名是 HTTPS） |
| 首页 404 / 静态资源 404 | 镜像里没带前端产物 | 确认用的是根目录 `Dockerfile`，且 `WEB_DIR=/app/web` |
| 部署前上传报 `ENOTFOUND cloudbaserun-code-cos.cloudbase.net` | 本机 DNS 瞬时故障 | 原样重试 |
| `npm i -g neon` 报 `ETARGET` | 淘宝镜像缺版本 | 加 `--registry=https://registry.npmjs.org` |

## 8. 配置模板（`deploy/.env.cloudbase`）

```ini
TCB_ENV_ID=flying-locust-d6gfrebk282e111e0
SERVICE_NAME=zhihu-exploration-card
PORT=8080
STORAGE=postgres
WEB_DIR=/app/web

# Neon 直连端点，必须带 sslmode=require（不要用 -pooler 那一个）
# 必须加双引号：Neon 的连接串常带 & 参数，不加引号会被 shell 当成命令分隔符，
# 变量被截断成空，容器回落到 127.0.0.1 并启动失败。
DATABASE_URL="postgresql://<user>:<pass>@<ep-xxx>.<region>.aws.neon.tech/<db>?sslmode=require&channel_binding=require"

# 跨境库必需，缺了会偶发 500
REQUEST_TIMEOUT=10s
PG_MAX_OPEN=8
PG_MAX_IDLE=2
PG_CONN_MAX_LIFE=5m

APP_ENV=production
ALLOWED_ORIGINS=https://zhihu-exploration-card-360818-10-1550628308.sh.run.tcloudbase.com
COOKIE_SECURE=true
SEED=true
TZ=Asia/Shanghai
```

## 9. 成本与容量

| 项 | 说明 |
|---|---|
| 云托管 | 1 核 2 GB ≈ 0.12 元/小时；`min=1` 常开约 2.9 元/天 |
| 缩容 | 非演示期可 `--min-num 0`，首个请求有 2~5 s 冷启动 |
| Neon | 免费版 0.5 GB 存储；闲置会自动休眠，首个查询 1~3 s |
| 个人版套餐 | 40,000 资源点/月，演示量级足够 |

## 10. 安全约定

1. **连接串只出现在** `deploy/.env.cloudbase`、`.env.local`、CloudBase 控制台环境变量；
   两个本地文件都已被 `.gitignore` 覆盖（`.env.*`）。
2. 命令行里通过 shell 变量传递 DSN，**不要把它直接拼进命令文本**；
   需要对输出做脱敏时用 `sed -E 's#postgres(ql)?://[^ "]*#<DSN>#g'`。
3. 服务端口只对公网开放 HTTPS 的 443（平台默认域名）；数据库走 Neon 公网 TLS，
   不在腾讯云 VPC 内，因此**不要**在库里存放敏感信息。
4. 仓库根 `cloudbaserc.json` 固定了 envId 与服务名，可以提交；`.neon`、`.env.local` 不要提交。

## 11. 刷表：把默认预置内容换成 15 张插画卡

从本版起默认预置内容就是 `NO.101–115` 的 15 张插画卡；**首次部署本版时，启动过程会自动清理旧版演示卡
（`NO.039–061`）及其抽卡、阅读、收藏、投票、评论记录**（用户、登录会话、知乎绑定保留）。这是一次性、
不可逆的内容替换，部署前务必先备份。

### 11.1 部署前：备份 + 预检

```bash
# 1) Neon 控制台 → 项目 → Restores/Branches，先建还原点或分支（最快，回滚直接切分支）
#    或用本地 Docker 跑一次 pg_dump（DSN 只从环境变量读，不要写进命令文本）：
set -a; . deploy/.env.cloudbase; set +a
docker run --rm -e PGPASSWORD -e PGSSLMODE="${PGSSLMODE:-require}" postgres:16-alpine \
  pg_dump "$DATABASE_URL" > "backup-neon-$(date +%F-%H%M).sql"

# 2) 预检：确认旧卡范围、是否已经存在 101–115
docker run --rm -e PGPASSWORD -e PGSSLMODE="${PGSSLMODE:-require}" postgres:16-alpine \
  psql "$DATABASE_URL" -c "SELECT card_no,status FROM cards ORDER BY card_no;" \
                       -c "SELECT biz_date,count(*) FROM daily_pool GROUP BY 1 ORDER BY 1 DESC LIMIT 5;" \
                       -c "SELECT count(*) AS draws FROM user_card_draws;"
```

判断标准：`cards` 里应只有 39–61 一类的旧卡（第一次切到插画内容时）。若已经存在 101–115，本次不会重写正文。

### 11.2 部署（触发清理 + 重种）

```bash
bash scripts/deploy_cloudbase.sh --yes      # 见第 4 节；--env-params 不含 CONTENT_SET，新默认值生效
```

- 新容器启动时执行 `seed.Load`：先清理旧卡，再写入 15 张预置卡与当日池。
- **发布完成前不要重启旧版本实例**：旧代码会把 `NO.042–061` 重新种回来。
- 清理是单事务；事务提交到新池写完之间，`/today` 可能短暂 `not_ready`，避开高峰期发布。

### 11.3 验收

```bash
D=https://zhihu-exploration-card-360818-10-1550628308.sh.run.tcloudbase.com
curl -s -o /dev/null -w "readyz=%{http_code}\n" "$D/readyz"
bash scripts/e2e_smoke.sh "$D"
```

```sql
SELECT count(*) FROM cards;                                                     -- 15
SELECT card_no,status FROM cards ORDER BY card_no;                              -- 101..115 published
SELECT count(*) FROM cards WHERE card_no BETWEEN 39 AND 61;                     -- 0
SELECT count(*) FROM daily_pool;                                                -- 15（当日）
SELECT count(*) FROM user_card_draws d JOIN cards c ON c.id=d.card_id
 WHERE c.card_no BETWEEN 39 AND 61;                                             -- 0
```

页面上：`/today` 显示 15 张池（`remaining=10`），抽一张后能打开阅读页（3 图 + 2 题），封面图片 200。

### 11.4 回滚

- Neon 控制台切回 11.1 建的还原点/分支；
- 控制台把服务流量回滚到上一版镜像（`tcb cloudrun traffic rollback`）；
- 旧内容删除不可逆，没有备份时无法恢复旧卡正文。
