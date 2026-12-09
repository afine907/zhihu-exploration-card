# 探索卡 · Exploration Card

看山插画卡面、杂志阅读页、双题互动、中英文切换、评论与海报的本地查看方式见 [插画阅读页接入说明](docs/editorial-reading.md)。默认预置内容是 60 张双语插画专题（`NO.101–115` + `NO.081–095` + `NO.201–230`）：启动时为旧卡补英文、插入新卡并把池扩到 60，同时下线旧版演示卡（`NO.039–061`）。

一个「每日抽卡 + 深度阅读」的 Web 应用：用户每天从卡池抽取认知卡片，逐张阅读、投票、收藏，并在轨迹页看到自己的认知地图。

仓库包含完整的前后端实现与部署配置：**Go 1.22 + Gin** 后端、**React 18 + TypeScript + Vite** 前端、**PostgreSQL / SQLite** 双存储适配器，以及部署到**阿里云 104 服务器**（Docker Compose）的完整编排。

线上地址：**http://47.253.141.104:8088**（部署手册见 [docs/aliyun-deploy.md](docs/aliyun-deploy.md)）。

![今日抽卡（桌面端）](docs/assets/screenshots/impl-today-final.png)

---

## 功能

| 模块 | 能力 |
|---|---|
| 今日 | 每日最多抽 10 张，上海时间 00:00 恢复额度。牌堆顶牌原地翻面，翻正后散落蓝银星尘。已读卡不再发放 |
| 阅读 | 全屏 Overlay 从卡片位置展开、分段内容渲染（导语 / 机制卡 / 结论 / 内嵌投票）、来源溯源、阅读进度（单调不回退） |
| 卡片库 | 六级认知分级筛选、游标分页 |
| 轨迹 | 已读统计、连续天数、时间线 |
| 我的 | 会话、能力位；动效由产品统一设定，系统开启「减弱动态」时自动降级 |
| 知乎登录 | OAuth 授权登录，右上角头像入口；用户主页展示资料、关注的人、创作，均支持「加载更多」 |

**关键工程约束**（实现细节见 [实现报告](docs/implementation-report.md)）：

- 幂等键绑定「一次点击」而非页面，重试复用同一个键，避免一次点击扣两张卡；
- 发牌靠 `uk_draw_user_card` 唯一约束 + 有界重试，不靠分布式锁；顺序按 `hash(userID, 业务日)` 对当日池确定性洗牌，同一用户当天稳定、不同账号各不相同；
- 未抽到的卡绝不返回正文，卡号也不能泄露（连抽模型下卡号连号，泄露第一张等于泄露整池）；
- 日切固定 Asia/Shanghai 00:00；写接口做同源校验 + 双窗口限流。

## 技术栈

- 后端：Go 1.22、Gin、pgx/v5、纯 Go SQLite（`glebarez/sqlite`，无 CGO）
- 前端：React 18、TypeScript、Vite 5、Tailwind 3、Motion（页面/抽卡/Overlay 过渡）、Vitest + Testing Library
- 部署：Docker 多阶段构建、Docker Compose、PostgreSQL（阿里云 104 单机）

## 目录结构

```
.
├── server/                     Go 后端
│   ├── cmd/api/                入口（env 驱动装配）
│   ├── internal/domain/        实体、枚举、领域错误
│   ├── internal/store/         Repo 端口 + sqlite / postgres 两个适配器
│   ├── internal/service/       today（抽卡）/ card / trajectory
│   ├── internal/transport/http Gin 路由、中间件、处理器
│   └── internal/seed/          演示内容
├── web/                        React 前端
│   ├── src/api/                类型契约 + HTTP 客户端（BASE 固定 /api/v1，同源）
│   ├── src/features/today/     抽卡状态机
│   ├── src/pages/              今日 / 阅读 / 卡片库 / 轨迹 / 我的
│   └── scripts/                视觉还原比对、端到端旅程脚本
├── Dockerfile                  单镜像（前端产物 + API 同进程），备用形态
├── deploy/
│   ├── server.Dockerfile       ★ API 镜像（当前部署使用）
│   ├── web.Dockerfile          ★ Nginx 镜像（当前部署使用）
│   ├── nginx.conf              SPA 回退 + /api、/readyz 反代 + 缓存策略
│   ├── compose.yaml            ★ PostgreSQL + API + Web 编排
│   └── .env.example            compose 环境变量样例
├── scripts/
│   ├── deploy_cloudbase.sh     CloudBase 部署脚本（历史方案，已停用）
│   ├── cloudbase_pg_check.py   CloudBase PG 预检（历史方案，已停用）
│   ├── e2e_smoke.sh            前后端联调验收（每日额度、抽空和阅读历史）
│   └── verify_all.sh           全量验收（单测 + 联调 + 视觉 + 旅程）
├── docs/
│   ├── tech-design.md          技术方案 v0.2
│   ├── implementation-report.md 实现报告（含 TDD 捕获的 4 个缺陷）
│   ├── aliyun-deploy.md        ★ 阿里云 104 部署手册（当前唯一部署目标）
│   ├── cloudbase-deploy.md     CloudBase 部署手册（历史方案，已停用）
│   ├── zhihu-oauth.md          ★ 知乎 OAuth 登录与用户数据接入
│   └── design-reference/       交互稿（HTML，视觉基准）
└── .github/workflows/ci.yml    CI：后端测试 + 前端测试/构建 + 镜像构建
```

## 本地运行

前置：Go ≥ 1.22、Node ≥ 18。

```bash
# 1. 后端（SQLite 内存库，自带演示数据，127.0.0.1:8787）
cd server && go run ./cmd/api -storage sqlite

# 2. 前端开发模式（Vite 代理 /api 到 8787）
cd web && npm install && npm run dev

# 3. 单端口同源联调（前端产物交给 Go 托管）
cd web && npm run build
cd ../server && go run ./cmd/api -storage sqlite -web ../web/dist -addr 127.0.0.1:8788
```

后端全部配置走环境变量 / 命令行参数（12-Factor）：

| 变量 | 默认 | 说明 |
|---|---|---|
| `STORAGE` | `postgres` | `postgres` \| `sqlite` |
| `DATABASE_URL` | — | PG DSN，优先级高于拆散的 `PG*` |
| `PGHOST` / `PGPORT` / `PGUSER` / `PGPASSWORD` / `PGDATABASE` / `PGSSLMODE` | 见代码 | 拆散字段，云上托管库用 `DATABASE_URL` 更省事 |
| `PG_MAX_OPEN` / `PG_MAX_IDLE` | `20` / `10` | 连接池上限；云上实例连接数差异大，按实例规格调 |
| `PG_CONN_MAX_LIFE` | `30m` | 连接生命周期；`0` 表示永不回收，云上 NAT 空闲断连后会复用到失效连接 |
| `REQUEST_TIMEOUT` | `3s` | 单个 `/api/v1` 请求的处理预算，超时返回 `50301` |
| `MAX_BODY_BYTES` | `65536` | 写接口请求体上限，超限返回 `40001` |
| `GZIP_ENABLED` | `true` | 置 `0` 关闭响应压缩（性能 A/B 时用来隔离「新增 gzip」与「前端拆包」的收益） |
| `LISTEN_ADDR` | `127.0.0.1:8787` | 监听地址 |
| `WEB_DIR` | 空 | 前端产物目录；设置后同源托管静态文件 |
| `SEED` | `true` | 启动时装载预置内容（幂等）：60 张双语插画卡（含 101–115 的英文回填），并清理旧版演示卡 |
| `CONTENT_SET` | `illustrated` | 演示内容集；`legacy` 已废弃，仅作兼容别名 |
| `FIXED_NOW` | 空 | 固定时钟，演示专用 |
| `COOKIE_SECURE` | `true` | HTTPS 下必须为 true |
| `ALLOWED_ORIGINS` | 空 | 允许的站点源（逗号分隔），写接口会校验 |
| `APP_ENV` | `development` | 环境标识 |
| `ZHIHU_OAUTH_APP_ID` / `ZHIHU_OAUTH_APP_KEY` | 源码内置 | 知乎 OAuth 凭证（App Key 只在后端用） |
| `ZHIHU_ACCESS_SECRET` | 源码内置 | 开放平台 Access Secret，读取关注/创作必需 |
| `ZHIHU_OAUTH_REDIRECT_URI` | 空 | 空则按请求 Host 推导回调地址 |

## 测试

```bash
cd server && go test ./... -count=1        # 后端 79 个测试函数（6 个包全绿）
cd web && npx vitest run                   # 前端 31 用例
cd web && npm run typecheck                # tsc --noEmit

# 前后端联调验收（需先起一个在 8788 监听的服务）
bash scripts/e2e_smoke.sh http://127.0.0.1:8788
```

## 内容生产（curator）

日更内容由 `cmd/curator` 生产：21:00 采集知乎证据 → LLM 写卡 → 自动 QC → 入库 →
编排次日候选池 → 预发布（`published_at = 次日 00:00`）。它是 cron 触发的一次性作业，
不常驻、不对外提供 HTTP；API 只读它写入的数据。

```bash
cd server

# 1) 健康检查：DB、知乎 CLI 额度、LLM 配置、目标日是否已跑过
go run ./cmd/curator doctor

# 2) 不联网验证全链路（假知乎 + 假模型，不写库、不发布）
go run ./cmd/curator run -dry-run

# 3) 本地 PG 全链路（假数据真入库，验证池与预发布）
DATABASE_URL='postgres://ec:ecpass@127.0.0.1:55432/exploration?sslmode=disable' \
  go run ./cmd/curator run -fixture -storage postgres

# 4) 生产模式：真实知乎 + 真实模型
DATABASE_URL='...' ZHIHU_CLI_BIN=/usr/local/bin/zhihu-cli \
  LLM_API_KEY=... LLM_MODEL=gpt-4o-mini \
  go run ./cmd/curator run

# 5) 查看某日运行与池
go run ./cmd/curator status -target-date 2026-12-07
```

没有外部模型时，可以走「当前会话当模型」的离线通道：先导出证据，再由 agent
按证据写 `drafts.json`，最后回放入库。

```bash
# 真实采集，导出证据（会消耗知乎检索额度）
go run ./cmd/curator collect -limit 2 -out data/runs/2026-12-09/evidence.json

# agent 阅读 evidence.json 后写出 drafts.json（sourceUrls 引用证据 URL）

# 回放：不调用 LLM、不重复采集
CURATOR_MIN=1 go run ./cmd/curator run \
  -evidence data/runs/2026-12-09/evidence.json \
  -drafts data/runs/2026-12-09/drafts.json \
  -target-date 2026-12-09 -limit 2
```

| 变量 | 默认 | 说明 |
|---|---|---|
| `CURATOR_STORAGE` / `STORAGE` | `postgres` | 存储后端 |
| `CURATOR_TARGET` | `20` | 目标池容量 |
| `CURATOR_PRESET_LIMIT` | `5` | 每日池内预置卡（priority=0）上限，其余给 Agent 卡 |
| `CURATOR_MIN` | `8` | 低于此值不写池，沿用上一期 |
| `CURATOR_GENERATE` | `25` | 生成候选数（吸收 QC 失败） |
| `CURATOR_WRITERS` | `3` | 并发生成数 |
| `CURATOR_GLOBAL` | `on` | 是否为每个议题额外检索全网来源 |
| `CURATOR_SAMPLE` | `0.2` | 发布后抽检比例，写 `data/runs/<date>/review.json` |
| `CURATOR_COOLDOWN_DAYS` / `CURATOR_RECYCLE_MAX` | `45` / `6` | 复用卡冷却与上限 |
| `ZHIHU_CLI_BIN` | `zhihu-cli` | 知乎官方 CLI 绝对路径 |
| `ZHIHU_ACCESS_SECRET` | 空 | headless 环境的 CLI 凭据 |
| `LLM_BASE_URL` / `LLM_API_KEY` / `LLM_MODEL` | OpenAI 兼容 / 空 / `gpt-4o-mini` | 模型网关 |

定时任务样例见 `deploy/curator.cron`，环境变量样例见 `deploy/curator.env.example`。

**发牌顺序**：预置卡 `priority=0` 整组先于 Agent 卡 `priority=1`；同优先级内仍按
`(userID, bizDate)` 确定性洗牌。池默认 5 张预置 + 15 张 Agent，读完预置卡自然进入 Agent 卡。

**配额自适应**：采集前会调用 `zhihu quota`，按 `zhihu_search` 当日剩余额度收缩议题数。
实测该账号额度为 `zhihu_search=10`、`global_search=10`、`hot_list=2`，所以单日最多约 10 张新鲜卡；
不足 20 张的部分由 45 天前的已发布卡复用补齐（`CURATOR_RECYCLE_MAX`）。

## 性能

A/B 口径是「同一台机器、同一 PostgreSQL 版本、同一份种子、两套独立库」，
基线取自 `main` 的 worktree，见 [docs/perf-report.md](docs/perf-report.md)。

```bash
# 1) 起性能专用 PostgreSQL（127.0.0.1:55433）与两套库
bash scripts/perf_env.sh up

# 2) 跑 A/B：5 轮负载（50 VU × 20s）+ 3 轮浏览器探针，结果写 docs/perf-report.md
bash scripts/perf_ab.sh --rounds 5 --vus 50 --duration 20s

# 3) 只跑确定性口径：每请求打多少次库（超出预算直接失败）
cd server && go test ./internal/service/today ./internal/service/trajectory -run xxx -bench . -benchmem

# 4) 首屏体积预算门禁（构建后执行，超预算退出码非 0）
cd web && npm run build && node scripts/perf_gate.mjs
```

配套工具：

- `server/cmd/loadgen` —— 标准库压测器：访客登录 → 抽满 20 张 → 持续读流量，按端点出 p50/p95/p99
- `web/scripts/perf_probe.mjs` —— Playwright 探针：4× CPU + Fast 3G，采集 FCP/LCP/TBT/CLS 与分类传输字节
- `server/internal/store/counting` —— `store.Repo` 计数装饰器，把 N+1 变成可断言的 `queries/op`
- `scripts/subset_fonts.py` / `scripts/gen_responsive_images.py` —— 字体子集化与 480/960 响应式插图生成

## 部署

> 当前**唯一部署目标**是阿里云 104 服务器 `47.253.141.104`，使用 Docker Compose 三容器形态。
> 完整手册（配置、发布、回滚、备份、排查）见 **[docs/aliyun-deploy.md](docs/aliyun-deploy.md)**。

### 阿里云 104（线上环境）

- 线上地址：http://47.253.141.104:8088
- 服务器目录：`/opt/zhihu-exploration-card/`
- 拓扑：web（Nginx，公网 8088）→ api（仅容器网络）→ db（PostgreSQL，仅回环端口）
- 发布方式：本机 `docker compose build` → `docker save` → `scp` → 服务器 `docker load` →
  `docker compose up -d --no-build --force-recreate`

```bash
# 本机构建并传输
docker compose -f deploy/compose.yaml build api web
docker save zhihu-exploration-card-api:local zhihu-exploration-card-web:local \
  | gzip > /tmp/zhihu-images.tar.gz
scp -i ~/.ssh/aliyun_104.pem /tmp/zhihu-images.tar.gz root@47.253.141.104:/root/

# 服务器更新（必须连带重建 web，避免 nginx 指向旧 API IP）
cd /opt/zhihu-exploration-card
docker load -i /root/zhihu-images.tar.gz
docker compose -f compose.yaml up -d --no-build --force-recreate
```

注意：线上使用固定演示时钟 `FIXED_NOW=2026-12-04T10:00:00+08:00`，因为种子卡池只覆盖一天；
纯 HTTP 部署需 `COOKIE_SECURE=false`，且安全组要放行 TCP 8088。

### Docker Compose（本地开发）

```bash
cp deploy/.env.example deploy/.env
docker compose -f deploy/compose.yaml --env-file deploy/.env up -d --build
# 打开 http://127.0.0.1:8088
```

### 知乎 OAuth 登录

凭证默认内置在 `server/internal/zhihu/config.go`（也可用环境变量覆盖）。
回调地址必须与知乎侧登记值一致，登录/关注/创作接口与错误码见
**[docs/zhihu-oauth.md](docs/zhihu-oauth.md)**。线上暂未配置 App Key，登录入口不可用。

### 历史方案：腾讯云开发 CloudBase（已停用）

单镜像（前端产物 + API 同进程）部署到 CloudBase 云托管。相关脚本与文档保留作历史参考：
`scripts/deploy_cloudbase.sh`、`deploy/.env.cloudbase.example`、**[docs/cloudbase-deploy.md](docs/cloudbase-deploy.md)**。
后续不再使用该方案。

## 已知边界

- 幂等表现在落在 PG（`idempotency_records` 表）或进程内 map；SQLite 模式为单机语义，且 SQLite 是纯内存库，重启即丢数据。
- 未做多租户与权限后台，分级内容由种子数据提供。
- 演示卡池只覆盖种子日期，线上以固定时钟维持可用；要做真实每日轮换需改造种子/编排逻辑。
- 线上无 HTTPS，Cookie 非 Secure，仅适合演示；数据只存在单机 PG 卷，无自动备份。

## 许可

未指定许可证。上 GitHub 前如需开源，建议补充 `LICENSE`（MIT / Apache-2.0）。
