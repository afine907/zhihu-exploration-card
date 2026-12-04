# 探索卡 · Exploration Card

一个「每日抽卡 + 深度阅读」的 Web 应用：用户每天从卡池抽取认知卡片，逐张阅读、投票、收藏，并在轨迹页看到自己的认知地图。

仓库包含完整的前后端实现与部署配置：**Go 1.22 + Gin** 后端、**React 18 + TypeScript + Vite** 前端、**PostgreSQL / SQLite** 双存储适配器，以及面向 **腾讯云开发 CloudBase 云托管**的单镜像 Dockerfile。

![今日抽卡（桌面端）](docs/assets/screenshots/impl-today-final.png)

---

## 功能

| 模块 | 能力 |
|---|---|
| 今日 | 不限次数连抽、服务端现算剩余数、四形态（未开始 / 部分 / 抽完 / 未就绪）、3D 翻卡、卡组条回看 |
| 阅读 | 分段内容渲染（导语 / 机制卡 / 结论 / 内嵌投票）、来源溯源、阅读进度（单调不回退） |
| 卡片库 | 六级认知分级筛选、游标分页 |
| 轨迹 | 已读统计、连续天数、时间线 |
| 我的 | 会话、能力位、动效偏好开关（`prefers-reduced-motion` 双向合并） |
| 知乎登录 | OAuth 授权登录，右上角头像入口；用户主页展示资料、关注的人、创作，均支持「加载更多」 |

**关键工程约束**（实现细节见 [实现报告](docs/implementation-report.md)）：

- 幂等键绑定「一次点击」而非页面，重试复用同一个键，避免一次点击扣两张卡；
- 发牌靠 `uk_draw_user_card` 唯一约束 + 有界重试，不靠分布式锁；
- 未抽到的卡绝不返回正文，卡号也不能泄露（连抽模型下卡号连号，泄露第一张等于泄露整池）；
- 日切固定 Asia/Shanghai 04:00；写接口做同源校验 + 双窗口限流。

## 技术栈

- 后端：Go 1.22、Gin、pgx/v5、纯 Go SQLite（`glebarez/sqlite`，无 CGO）
- 前端：React 18、TypeScript、Vite 5、Tailwind 3、Vitest + Testing Library
- 部署：Docker 多阶段构建、CloudBase 云托管、CloudBase PostgreSQL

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
├── Dockerfile                  ★ 单镜像（前端产物 + API 同进程），CloudBase 云托管用这个
├── deploy/
│   ├── server.Dockerfile       API 镜像（compose 分容器形态）
│   ├── web.Dockerfile          Nginx 镜像（compose 分容器形态）
│   ├── nginx.conf              SPA 回退 + /api 反代 + 缓存策略
│   ├── compose.yaml            PostgreSQL + API + Web 本机完整编排
│   └── .env.example            compose 环境变量样例
├── scripts/
│   ├── deploy_cloudbase.sh     ★ CloudBase 部署计划（可执行，P0→P6，幂等）
│   ├── cloudbase_pg_check.py   把内嵌 schema 逐条打到云上 PG，验证 DDL 与权限
│   ├── e2e_smoke.sh            前后端联调验收（24 项断言）
│   └── verify_all.sh           全量验收（单测 + 联调 + 视觉 + 旅程）
├── docs/
│   ├── tech-design.md          技术方案 v0.2
│   ├── implementation-report.md 实现报告（含 TDD 捕获的 4 个缺陷）
│   ├── cloudbase-deploy.md     ★ CloudBase 部署手册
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
| `LISTEN_ADDR` | `127.0.0.1:8787` | 监听地址 |
| `WEB_DIR` | 空 | 前端产物目录；设置后同源托管静态文件 |
| `SEED` | `true` | 启动时装载演示内容（幂等） |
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

## 部署

### Docker Compose（本机 / 单机）

```bash
cp deploy/.env.example deploy/.env
docker compose -f deploy/compose.yaml --env-file deploy/.env up -d --build
# 打开 http://127.0.0.1:8088
```

### 知乎 OAuth 登录

凭证默认内置在 `server/internal/zhihu/config.go`（也可用环境变量覆盖）。
回调地址必须与知乎侧登记值一致，登录/关注/创作接口与错误码见
**[docs/zhihu-oauth.md](docs/zhihu-oauth.md)**。

### 腾讯云开发 CloudBase（云托管）

单镜像即可上线：前端产物与 API 同进程，同源，因此无需反代与 CORS。

```bash
cp deploy/.env.cloudbase.example deploy/.env.cloudbase   # 填控制台的 PG 连接信息
bash scripts/deploy_cloudbase.sh --dry-run               # 干跑，确认要做的事
bash scripts/deploy_cloudbase.sh                         # 部署 + 回填域名 + 线上验收
```

脚本实现的是 `docs/cloudbase-deploy.md` 里的 P0→P6 计划：自检 → 读配置 → 校验数据库 →
（可选）本地镜像 → 云托管部署 → 解析域名并回填 `ALLOWED_ORIGINS` → `/healthz`、`/readyz` 与 24 项 e2e 断言。

数据库直接使用环境自带的托管 PostgreSQL（租户隔离，无需自建实例），表结构由服务启动时自动迁移创建。
环境变量清单、手工等价命令与排查表见 **[docs/cloudbase-deploy.md](docs/cloudbase-deploy.md)**。

## 已知边界

- 幂等表现在落在 PG（`idem` 表）或进程内 map；SQLite 模式为单机语义。
- 未做多租户与权限后台，分级内容由种子数据提供。
- 云托管为按量计费能力，免费体验环境的资源点不足以长期在线，正式使用需付费环境。

## 许可

未指定许可证。上 GitHub 前如需开源，建议补充 `LICENSE`（MIT / Apache-2.0）。
