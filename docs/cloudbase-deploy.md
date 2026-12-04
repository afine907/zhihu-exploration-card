# 部署到腾讯云开发 CloudBase

本项目是「Go API + React 静态产物」的一体化应用，部署形态选择 **云托管（CloudBase Run）+ CloudBase 自带的托管 PostgreSQL**：

> **数据库不自建。** 直接用环境提供的托管 PostgreSQL 实例（租户隔离、自动备份、连接地址由控制台下发），
> 不要在云托管里跑 `postgres` 镜像、也不要单独买一台机自己装库 —— 那样既丢了托管库的隔离与运维能力，
> 还要自己处理持久化与备份。本仓库 `deploy/compose.yaml` 里的 `db` 服务**只用于本机开发**。

- 前端 `client.ts` 的 `BASE` 固定为同源相对路径 `/api/v1`，所以**单容器、单端口**即可，不需要 Nginx 反代，也不需要 CORS；
- 后端原生支持 `WEB_DIR` 同源托管静态文件，`Dockerfile` 已把前端产物和 Go 二进制打进同一个镜像；
- 仓储层有 PostgreSQL 适配器，启动时自动执行迁移（`schema_migrations` 版本表），不需要手动建表。

> 云托管**仅支持上海地域**、**仅支持 amd64 镜像**，且为按量计费能力。免费体验环境的资源点不足以长期在线，正式使用需付费环境。

### 体验版环境的两个硬限制（实测）

当前账号的环境 `flying-locust-d6gfrebk282e111e0`（体验版，ap-shanghai）实测结果：

1. **云托管资源未开通**：`tcb cloudrun deploy` 返回 `[CreateCloudRunServer] 云托管资源未开通`。
   云托管属按量计费能力，体验版套餐不支持开通，CLI 也没有自助开通命令 —— 需要在控制台
   开通云托管（会引导到计费/套餐调整）。
2. **传统模式环境没有 PostgreSQL**：`tcb env detail` 显示 `Database [Not enabled]`，
   而 PG 模式**仅新建环境支持**，存量传统模式环境不能升级。

因此正式部署的前置动作是：**开通云托管** + **新建一个 PostgreSQL 模式的环境**，
拿到新 envId 后第 4 节的命令可直接复用。若暂时只有体验版，可以先在本机用
`docker compose`（见 README）验证，或用 `STORAGE=sqlite` 部署做通路演示
（容器本地盘是临时的，重启即丢数据，不要用于生产）。

---

## 1. 前置检查

```bash
node -v          # ≥ 18（CloudBase CLI 要求）
docker version   # 本地验证镜像用；云端构建时非必需
npm i -g @cloudbase/cli
tcb -v
```

登录（设备码授权，终端会打印链接和用户码）：

```bash
tcb login
tcb env list        # 确认能看到环境
```

只有环境级 API Key 时（无腾讯云账号也行）：

```bash
tcb login --cloudbase-api-key -e <envId>
```

国内站 / 国际站账号体系独立，选错的表现是「登录成功但看不到环境」。本项目按国内站（`cloud.tencent.com`）编写。

## 2. 准备数据库（使用环境自带的托管 PG）

环境必须是 **PostgreSQL 模式**：创建环境时选择 PostgreSQL 数据库，平台会自动开通一个托管 PostgreSQL 实例，
每个环境独立、租户隔离，**不需要我们创建实例、建库或跑任何数据库容器**。PG 模式仅新环境支持，存量传统模式环境不能升级。

在控制台 **数据库 → 连接信息** 拿到 host / port / database / user / password（这些是平台下发到该环境的独占连接信息）。
业务表由服务启动时的自动迁移创建，不需要提前执行 SQL。两种填法二选一：

```bash
# A. 单个 DSN（推荐，ConfigFromEnv 里 DSN 优先级最高）
DATABASE_URL=postgres://<user>:<password>@<host>:<port>/<db>?sslmode=require

# B. 拆散字段
PGHOST=... PGPORT=5432 PGUSER=... PGPASSWORD=... PGDATABASE=... PGSSLMODE=require
```

要点：

- **SSL**：CloudBase PG 的托管实例通常要求 SSL，DSN 里带 `?sslmode=require`（或设 `PGSSLMODE=require`）。缺省 `disable` 会连不上。
- **网络**：云托管访问云开发数据库走内网，需要在云托管服务设置里**开启私有网络**并选对 VPC/子网；走公网则要确认实例开放了公网地址，并收紧账号权限。
- **账号**：给业务单独建账号，只授予所需 schema/表权限；密码只放环境变量，不要进仓库（`.env` 已在 `.gitignore` 里）。

## 3. 本地先验证镜像

```bash
# 构建（上下文必须是仓库根目录）
docker build -f Dockerfile -t zhihu-exploration-card:latest .

# 用 SQLite 快速起一个，确认镜像本身没问题
docker run --rm -p 8080:8080 -e STORAGE=sqlite zhihu-exploration-card:latest
curl -s localhost:8080/healthz        # ok
```

生产模式的容器还要额外给 `ALLOWED_ORIGINS`，否则写接口会被同源校验挡掉（见第 6 节）。

## 4. 部署

云托管支持「代码部署」：CLI 把仓库打包上传，平台按 `Dockerfile` 构建镜像。仓库根的 `Dockerfile` 会被自动识别。

```bash
tcb cloudrun deploy \
  -e <envId> \
  -s zhihu-exploration-card \
  --source . \
  --port 8080 \
  --env-params '{
    "STORAGE":"postgres",
    "DATABASE_URL":"postgres://<user>:<password>@<host>:<port>/<db>?sslmode=require",
    "APP_ENV":"production",
    "COOKIE_SECURE":"true",
    "SEED":"true",
    "TZ":"Asia/Shanghai",
    "ALLOWED_ORIGINS":"https://<服务默认域名>"
  }' \
  --force --yes --wait
```

注意：

- `--env-params` 是**整包替换**，不是按 key 合并。改一个变量也要把其余变量全部带上，否则会被删掉；不传则保持线上原值。
- 值必须是字符串（`{"PORT":8080}` 会被拒绝）。
- `--port` 必须与容器实际监听端口一致；镜像里用 `PORT` 变量承接，默认 8080。
- `--wait` 会阻塞轮询到部署完成（最长 30 分钟），CI 里用它可以拿到明确的成败。

服务列表与访问域名：

```bash
tcb cloudrun list -e <envId>
# 默认域名形如 https://<service>-<random>.<region>.app.tcloudbase.com
```

首次部署时 `ALLOWED_ORIGINS` 可以先填默认域名，拿到域名后再用同一条命令重发一次。

## 5. 部署后验收

```bash
BASE=https://<服务默认域名>

curl -s "$BASE/healthz"          # ok
curl -s "$BASE/readyz"           # 就绪（含依赖检查）
bash scripts/e2e_smoke.sh "$BASE"   # 24 项联调断言，脚本会自动带 Origin 头
```

`e2e_smoke.sh` 会用 `BASE` 自身作为 `Origin`，因此能直接验收 production 模式的环境；如需模拟别的源，用 `ORIGIN=https://other.example.com bash scripts/e2e_smoke.sh "$BASE"`。

## 6. 环境变量清单

| 变量 | 生产取值 | 说明 |
|---|---|---|
| `STORAGE` | `postgres` | 镜像默认即 postgres |
| `DATABASE_URL` | PG DSN | 或用 `PG*` 拆散字段 |
| `APP_ENV` | `production` | **关键**：production 下未配 `ALLOWED_ORIGINS` 会一律拒绝写请求 |
| `ALLOWED_ORIGINS` | `https://<服务域名>` | 逗号分隔可多个；写接口按此校验同源 |
| `COOKIE_SECURE` | `true` | HTTPS 下必须为 true，否则浏览器不回传会话 Cookie |
| `SEED` | `true` | 首次启动装载演示内容（幂等，已有卡则跳过） |
| `TZ` | `Asia/Shanghai` | 业务按 04:00 日切，镜像已装 tzdata |
| `WEB_DIR` | `/app/web` | 镜像内已设，前端同源托管 |
| `PORT` | `8080` | 与 `--port` 一致 |
| `FIXED_NOW` | 留空 | 演示用固定时钟，生产不要设 |
| `ZHIHU_OAUTH_APP_ID` / `ZHIHU_OAUTH_APP_KEY` | 见 `internal/zhihu/config.go` 内置值 | 知乎 OAuth 凭证；环境变量优先级更高 |
| `ZHIHU_ACCESS_SECRET` | 同上 | 读取授权用户的关注/创作必需；**不要提交真实值** |
| `ZHIHU_OAUTH_REDIRECT_URI` | `https://<服务域名>/api/v1/auth/zhihu/callback` | 必须与知乎开放平台登记的回调地址**完全一致**；留空会按请求 Host 推导，网关改写 Host 时必须显式指定 |

> 知乎 OAuth 的回调地址必须与知乎侧登记值一致。云托管默认域名每次新建服务会变，
> 换域名后要同步改知乎登记值，或用 `ZHIHU_OAUTH_REDIRECT_URI` + 自定义域名固定下来。

## 7. 排查

| 现象 | 原因 | 处理 |
|---|---|---|
| 写接口 403 / `40301 跨域请求被拒绝` | `APP_ENV=production` 但没配 `ALLOWED_ORIGINS`，或配的域名与实际访问域名不一致 | 补上正确的 `ALLOWED_ORIGINS` 后重新部署 |
| 登录后刷新又变未登录 | HTTPS 下 `COOKIE_SECURE=false`，或反向代理改写了协议 | 设为 `true` |
| 启动即退出，日志 `init storage` 报错 | `DATABASE_URL` 不可达 / 缺 `sslmode=require` / 未开私有网络 | 按第 2 节核对连接信息与网络 |
| 数据库连上了但没有表 | 迁移失败被 `log.Fatalf` 终止 | 看日志里的 `postgres: migrate:` 具体 SQL 错误；通常是权限不足 |
| 数据重启就没了 | 用了 `STORAGE=sqlite`（容器本地盘是临时的） | 生产必须用 postgres |
| 镜像拉取或构建失败 | 非 amd64 镜像、或云端访问外网依赖慢 | 用 `--build-arg NPM_REGISTRY=https://registry.npmmirror.com --build-arg GOPROXY=https://goproxy.cn,direct`（代码部署时在控制台构建配置里指定） |
| 冷启动慢 | 最小实例数为 0 | 控制台把最小实例调到 1，或改用「持续运行」模式 |

日志在控制台 **服务详情 → 日志**，也可用 CLI 的 `tcb cloudrun` 子命令查看（`tcb cloudrun -h` 列全部）。

## 8. 回滚与灰度

每次部署生成一个不可变版本，支持按比例切流量：

```bash
tcb cloudrun deploy ... --traffic   # 发布新版本但不切流量
```

随后在控制台「流量配置」把新版本比例调上去；出问题把流量切回旧版本即可，不需要重新构建。

## 9. CI/CD

`.github/workflows/ci.yml` 已在 PR 阶段跑后端测试、前端测试/构建和镜像构建。要接自动部署，在仓库 Secrets 里放 `TENCENTCLOUD_SECRET_ID` / `TENCENTCLOUD_SECRET_KEY`，再加一个 main 分支的 job：

```bash
tcb login --apiKeyId "$SECRET_ID" --apiKey "$SECRET_KEY"
tcb cloudrun deploy -e "$ENV_ID" -s zhihu-exploration-card --source . --port 8080 \
  --env-params "$ENV_PARAMS_JSON" --force --yes --wait
```

环境变量 JSON 建议放在仓库 Secret 里，避免把数据库密码写进工作流文件。
