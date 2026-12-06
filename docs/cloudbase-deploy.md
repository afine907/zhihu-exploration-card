# 部署到腾讯云开发 CloudBase（历史方案与踩坑记录）

> **当前标准流程见 [cloudbase-runbook.md](cloudbase-runbook.md)**，本文只保留历史演进与实测结论。
> 阿里云 104 的部署见 [aliyun-deploy.md](aliyun-deploy.md)。

本项目是「Go API + React 静态产物」的一体化应用，部署形态：**云托管（CloudBase Run）单容器 + 环境自带的托管 PostgreSQL**。

- 前端 `client.ts` 的 `BASE` 固定为同源相对路径 `/api/v1`，所以**单容器、单端口**即可，不需要 Nginx 反代、不需要 CORS；
- 后端原生支持 `WEB_DIR` 同源托管静态文件，`Dockerfile` 已把前端产物和 Go 二进制打进同一个镜像；
- 仓储层有 PostgreSQL 适配器，启动时自动执行迁移（`schema_migrations` 版本表），不需要手动建表；
- **数据库不自建**：直接用环境提供的托管 PG 实例（租户隔离、自动备份、连接信息由控制台下发）。
  `deploy/compose.yaml` 里的 `db` 服务**只用于本机开发**，不要搬到云上。

> 云托管**仅支持上海地域**、**仅支持 amd64 镜像**、按量计费。代码部署时平台把镜像构建并推送到账号下 TCR 个人版。

> ⚠️ **2026-12-06 实测结论（务必先读）**：
> **微型规格（共享 CPU/内存）的托管 PostgreSQL 无法被云托管容器直连。**
> 该规格既不提供外网 IPv4（需升标准规格），控制台也不展示任何内网地址；容器内实测
> `10.1.43.147:6543`（Supavisor 连接池）、`30.106.77.8:50880`（直连端口）全部 TCP 超时，
> 主机名也无法解析。它只对 CloudBase 自己的网关开放，供 SDK / HTTP API 使用。
> 标准规格约 160 元/月起，演示场景不划算。
>
> **当前采用的外部库方案（已上线）**：Neon 免费版（`ap-southeast-1` 新加坡），
> 通过环境变量 `DATABASE_URL` 直连（用 **unpooled** 端点，避免 PgBouncer 事务模式
> 破坏 pgx 的预处理语句缓存）。连接串保存在 `deploy/.env.cloudbase`（已 gitignore），
> 用 `neon env pull` 拉取到 `.env.local`。
>
> **跨境库必须放宽请求超时**：默认 `REQUEST_TIMEOUT=3s`，而首查（含 TLS + 冷启动）
> 实测要 2~3 秒，会被直接掐断并返回 500。线上配置为：
> `REQUEST_TIMEOUT=10s`、`PG_MAX_OPEN=8`、`PG_MAX_IDLE=2`、`PG_CONN_MAX_LIFE=5m`。
>
> 另外：**云托管默认拿不到容器 stdout**，排查启动失败时应临时开启 `STARTUP_DIAG=1`
> 把错误经 HTTP 暴露出来，否则只能看到 `connection refused` 的探针信息。

---

## 1. 当前环境的实测事实

环境 `flying-locust-d6gfrebk282e111e0`（体验版，ap-shanghai，2026-12-04 创建，2027-06-04 到期）：

```
$ tcb env detail -e flying-locust-d6gfrebk282e111e0
Plan: 体验版      Region: ap-shanghai      Environment Type: baas
📦 Database  → postgres-kzpqofim   RUNNING     ← PG 模式，托管库已就绪
📁 Storage   → 666c-flying-locust-...storage.tcloudbase.com
⚡ Functions → namespace flying-locust-d6gfrebk282e111e0
```

| 结论 | 依据 |
|---|---|
| 该环境**是 PG 模式**，托管 PostgreSQL 已在运行 | `tcb env detail` 的 Database 段；`postgres-kzpqofim` RUNNING |
| **云托管目前不可用：资源未开通** | 实跑 `tcb cloudrun deploy` 返回 `[CreateCloudRunServer] 云托管资源未开通` |
| 根因是环境为**预付费（体验版）**，不是按量计费 | `tcb api tcb DescribeEnvFreeQuota` 返回 `Env Is Not PostPaid` |
| `tcb cloudrun list` 返回空表**不代表**云托管可用 | 未开通时该命令同样正常返回空列表 —— 不能用它判断可用性 |
| 控制台看不到「创建环境」入口 | 体验版**每账号限 1 个**免费环境，已有环境后该入口不再展示；要再加环境须先转付费 |
| 数据库侧无需新建环境 | 现有环境即 PG 模式，schema 已用 `scripts/cloudbase_pg_check.py` 预建并验证通过 |

> 早期版本的本文档曾判断「云托管未开通、环境是传统模式、必须新建 PG 环境」，该判断**已作废**，以上表为准。

---

## 2. 可执行部署计划

共 6 个阶段，每阶段有明确产物与验收点。**`scripts/deploy_cloudbase.sh` 就是这个计划的实现**，幂等、可重复执行。

| 阶段 | 动作 | 产物 / 验收 |
|---|---|---|
| **P0** | 工具链与仓库自检：`tcb` 已装、已登录、根目录有 `Dockerfile`、有 `python` | 全部 ✓ 才继续，否则明确报缺什么 |
| **P1** | 读配置：`deploy/.env.cloudbase`（含 DB 连接信息），确认环境可见 | 打印 envId / service / port |
| **P2** | 数据库校验：`DATABASE_URL` 或 `PG*` 必填；`PGSSLMODE` 缺省按 `disable`（微型规格不支持 SSL）；组装 `--env-params` JSON | 打印变量清单（密码打码）；缺连接信息则中止并提示去哪拿 |
| **P2b** | （云托管未开通时的替代验证）`python scripts/cloudbase_pg_check.py -e <envId>` 把 schema 逐条打到云上 PG | 27/27 通过，`public` 下建出全部业务表 |
| **P3** | 可选本地镜像验证：`docker build` + 用 SQLite 起容器打 `/healthz` | 200；验证 Dockerfile 与大包体积 |
| **P4** | 云托管代码部署：`tcb cloudrun deploy --source . --port 8080 --env-params ... --force --wait` | 平台按根目录 Dockerfile 构建；返回成功 |
| **P5** | 解析服务默认域名；若 `ALLOWED_ORIGINS` 为空则**自动回填并重发一次部署** | 拿到 `https://xxx.ap-shanghai.app.tcloudbase.com` |
| **P6** | 线上验收：`/healthz`、`/readyz`、`scripts/e2e_smoke.sh` | 全绿，否则按第 5 节排查 |

### 一键执行

```bash
# 1. 准备配置（含数据库密码，该文件已被 .gitignore 排除）
cp deploy/.env.cloudbase.example deploy/.env.cloudbase
#    打开控制台「数据库 → 连接信息」，把 host/port/user/password/database 填进去

# 2. 干跑：只打印将要做的事，不产生任何副作用
bash scripts/deploy_cloudbase.sh --dry-run

# 3. 真正执行
bash scripts/deploy_cloudbase.sh
```

参数：

| 参数 | 作用 |
|---|---|
| `--dry-run` | 打印全部动作，不做任何变更（不部署、不 curl） |
| `--with-local-image` | 部署前先本地构建镜像 + 起容器验证 |
| `--no-wait` | 不等云端构建完成（排查时用） |
| `--yes` | 跳过脚本自身的确认提示（CI 用） |

### 手工等价命令（不想用脚本时）

```bash
tcb cloudrun deploy -e flying-locust-d6gfrebk282e111e0 \
  -s zhihu-exploration-card \
  --source . --port 8080 \
  --env-params '{"STORAGE":"postgres","PGHOST":"...","PGPORT":"5432","PGUSER":"...","PGPASSWORD":"...","PGDATABASE":"...","PGSSLMODE":"disable","APP_ENV":"production","COOKIE_SECURE":"true","SEED":"true","TZ":"Asia/Shanghai","WEB_DIR":"/app/web","PORT":"8080","ALLOWED_ORIGINS":"https://<服务域名>"}' \
  --force --wait
```

必须知道的四个坑：

- **只认 `--source` 根目录下的 `Dockerfile`**（放在 `deploy/` 下会报找不到）。
- `--env-params` 是**整包替换**，不是按 key 合并：改一个变量也要把其余全部带上，不传则保留线上原值，传 `{}` 会清空。
- 值必须是**字符串**，`{"PORT":8080}` 会被拒绝。
- `--open-access-types` **不要传**：默认就是 `OA,PUBLIC,MINIAPP`，一旦传入会整体覆盖，漏写 `MINIAPP` 会让小程序调用挂掉。

---

## 3. 数据库接入

PG 模式的服务端接入走 **PostgreSQL 原生协议**（云函数 / 云托管 / 自有后端均适用）。连接信息在控制台 **PostgreSQL → 配置**（或「数据库设置」页），但**三个字段需要你主动去拿**：

| 字段 | 怎么拿 |
|---|---|
| 地址 + 端口 | 「网络配置 → 外网 IPv4 地址」点**开启**（内网地址为 `-` 时说明只给了外网；端口默认 5432）；若连不上，去「安全组 → 关联安全组」放行 5432 |
| 密码 | 「数据库密码 → 重置密码」。**密码创建后不可查看，只能重置**，现在没有连接所以不影响任何东西 |
| 账号 / 库名 | `cloudbase_postgres_<实例ID>` / 实例ID 本身。本环境实测：库 `postgres-kzpqofim`，管理员账号 `cloudbase_postgres_postgres_kzpqofim`（BYPASSRLS） |

> **SSL**：SSL 加密**仅标准规格实例支持**。实例规格是「微型（共享 CPU 及内存）」时开不了 SSL，`PGSSLMODE` 必须是 `disable`；
> 标准规格开了 SSL 才用 `require`（本环境为微型，故用 disable）。

```bash
# 方式 A：单个 DSN（ConfigFromEnv 里 DSN 优先级最高）
DATABASE_URL=postgres://<user>:<password>@<host>:5432/<db>?sslmode=disable

# 方式 B：拆散字段（脚本在 PGSSLMODE 为空时按 disable 尝试并提示）
PGHOST=... PGPORT=5432 PGUSER=... PGPASSWORD=... PGDATABASE=... PGSSLMODE=disable
```

代码侧无需改动：`server/internal/store/postgres/repo.go` 的 `ConfigFromEnv()` 已经同时支持这两种写法。

要点：

- **SSL**：托管实例要求 SSL，缺省 `disable` 会连不上。
- **网络**：若控制台只给内网地址，需要为云托管服务开启**私有网络（VPC）**并在 `deploy/.env.cloudbase` 里填 `VPC_CONFIG_JSON`，脚本会自动带上 `--vpc-config`；若给的是公网地址则无需 VPC。
- **账号**：给业务单独建账号并最小授权；密码只放环境变量或 `deploy/.env.cloudbase`，不进仓库。

---

## 4. 环境变量清单

| 变量 | 生产取值 | 说明 |
|---|---|---|
| `STORAGE` | `postgres` | 镜像默认即 postgres |
| `DATABASE_URL` | PG DSN | 或用 `PG*` 拆散字段 |
| `PGHOST/PGPORT/PGUSER/PGPASSWORD/PGDATABASE/PGSSLMODE` | 见控制台 | 微型规格用 `disable`；标准规格开 SSL 才 `require` |
| `APP_ENV` | `production` | **关键**：production 下未配 `ALLOWED_ORIGINS` 会一律拒绝写请求 |
| `ALLOWED_ORIGINS` | `https://<服务域名>` | 逗号分隔可多个；脚本 P5 会自动回填 |
| `COOKIE_SECURE` | `true` | HTTPS 下必须为 true，否则浏览器不回传会话 Cookie |
| `SEED` | `true` | 首次启动装载演示内容（幂等，已有卡则跳过） |
| `TZ` | `Asia/Shanghai` | 业务按 00:00 日切，镜像已装 tzdata |
| `WEB_DIR` | `/app/web` | 镜像内已设，前端同源托管 |
| `PORT` | `8080` | 必须与 `--port` 一致 |
| `FIXED_NOW` | 留空 | 演示用固定时钟，生产不要设 |
| `ZHIHU_OAUTH_APP_ID` / `ZHIHU_OAUTH_APP_KEY` | 见 `internal/zhihu/config.go` 内置值 | 环境变量优先级更高 |
| `ZHIHU_ACCESS_SECRET` | 同上 | 读取授权用户的关注/创作必需 |
| `ZHIHU_OAUTH_REDIRECT_URI` | `https://<服务域名>/api/v1/auth/zhihu/callback` | 必须与知乎开放平台登记值**完全一致**；留空按请求 Host 推导 |

> 回调地址必须与知乎侧登记值一致。云托管默认域名随服务创建而定（不随版本变化），
> 换服务名或换环境后要同步改知乎登记值，或绑自定义域名后用 `ZHIHU_OAUTH_REDIRECT_URI` 固定。

---

## 5. 排查

| 现象 | 原因 | 处理 |
|---|---|---|
| 写接口 403 / `40301 跨域请求被拒绝` | `APP_ENV=production` 但 `ALLOWED_ORIGINS` 为空或与实际访问域名不一致 | 重跑脚本（P5 会自动回填），或手工补上后重新部署 |
| `/readyz` 非 200，日志 `init storage` 报错 | 数据库不可达：SSL 模式与实例规格不匹配（微型用 `require` / 标准未开 SSL 用 `require`）、地址不可达、密码错 | 按第 3 节核对；内网地址要配 `VPC_CONFIG_JSON` |
| 连上了但表不存在 | 迁移失败被 `log.Fatalf` 终止 | 看日志里 `postgres: migrate:` 的具体 SQL 错误，通常是权限不足 |
| 部署报「找不到 Dockerfile」 | Dockerfile 不在 `--source` 根目录 | 确认仓库根有 `Dockerfile`（本仓库已挪到根） |
| 部署报 `[CreateCloudRunServer] 云托管资源未开通` | 环境是预付费（体验版），云托管走按量计费 | 先把环境**转付费/按量套餐**（控制台「套餐用量 / 环境管理 → 管理环境」），再开云托管。`DescribeEnvFreeQuota` 返回 `Env Is Not PostPaid` 可确诊 |
| 服务起来但访问 403 | 访问策略只开了 `OA` | 不要手写 `--open-access-types`，用默认值 |
| 登录后刷新又变未登录 | `COOKIE_SECURE=false` 或网关改写协议 | 设为 `true` |
| 数据重启就没了 | 用了 `STORAGE=sqlite`（容器本地盘临时） | 生产必须 postgres |
| 构建慢 / 依赖装不上 | 云端访问 npm / Go 模块慢 | 构建参数 `NPM_REGISTRY=https://registry.npmmirror.com`、`GOPROXY=https://goproxy.cn,direct` |
| 冷启动慢 | 最小实例数为 0 | 控制台把最小实例调 1，或改「持续运行」模式 |

日志：控制台 **云托管 → 服务详情 → 日志**，或 CLI：

```bash
tcb cloudrun logs -e <envId>                 # 看用法：build / process
tcb cloudrun record -e <envId>               # 部署记录（取 BuildId / RunId）
```

---

## 6. 回滚与灰度

每次部署生成一个不可变版本，可先发不切流量再切：

```bash
tcb cloudrun deploy ... --traffic        # 发布新版本但不切流量
tcb cloudrun traffic promote -e <envId>  # 或控制台「流量配置」按比例切
tcb cloudrun traffic rollback -e <envId> # 出问题切回旧版本，无需重新构建
```

> `--traffic` 不能与 `--wait` 同用。

---

## 7. CI/CD

`.github/workflows/ci.yml` 已在 PR 阶段跑后端测试、前端测试/构建与镜像构建。接自动部署：在仓库 Secrets 放 `TENCENTCLOUD_SECRET_ID` / `TENCENTCLOUD_SECRET_KEY` / `CLOUDBASE_ENV_PARAMS_JSON`，main 分支 job：

```bash
tcb login --apiKeyId "$SECRET_ID" --apiKey "$SECRET_KEY"
bash scripts/deploy_cloudbase.sh --yes --no-wait   # 环境变量由 Secret 注入进程环境即可
```

脚本的环境变量优先级高于 `deploy/.env.cloudbase`，所以 CI 里不需要落盘任何密钥文件。
