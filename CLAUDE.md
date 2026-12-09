# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 常用命令

后端（Go 1.22，无需 CGO）：

```bash
cd server
go test ./... -count=1                     # 全量测试（PostgreSQL 用例在无 PG_TEST_DSN 时自动跳过）
go test ./internal/service/today -run TestDraw -v   # 单个包 / 单个用例
go vet ./... && gofmt -l .                 # CI 同款检查；gofmt 有输出即失败
go run ./cmd/api -storage sqlite           # 本机跑：内存 SQLite，127.0.0.1:8787，自带种子数据

# 需要真实 PG 的适配器一致性测试（通常配合 deploy/compose.yaml 起的库）
PG_TEST_DSN='postgres://ec:ecpass@127.0.0.1:55432/exploration?sslmode=disable' go test ./...
# 打真实知乎开放平台（默认跳过，会消耗接口额度）
ZHIHU_LIVE=1 go test ./internal/zhihu -run TestLiveFollowees
```

前端（Node ≥ 18，Vite + Vitest）：

```bash
cd web
npm ci
npm run typecheck                          # tsc --noEmit
npm test                                   # vitest run
npx vitest run src/pages/__tests__/TodayPage.test.tsx   # 单个测试文件
npx vitest run -t "用例名"                  # 按用例名过滤
npm run build                              # tsc -b + vite build（类型错误会让构建失败）
npm run dev                                # Vite 5173，/api 代理到 127.0.0.1:8787
```

单端口同源联调与验收：

```bash
cd web && npm run build
cd ../server && go run ./cmd/api -storage sqlite -web ../web/dist -addr 127.0.0.1:8788
bash scripts/e2e_smoke.sh http://127.0.0.1:8788     # 接口断言（游客抽 3 张免费额度 → 第 4 张 40304、幂等重放、阅读入轨迹），可重复执行
bash scripts/verify_all.sh <impl> <design-ref>      # 后端+前端+e2e+视觉+双端旅程
```

Docker：

```bash
# 三容器形态（PostgreSQL + API + Nginx），本地默认只绑 127.0.0.1
cp deploy/.env.example deploy/.env
docker compose -f deploy/compose.yaml --env-file deploy/.env up -d --build

# 备用单镜像形态（前端产物 + API 同进程；当前线上不使用）
docker build -t zhihu-exploration-card:latest .
# 当前线上的发布流程见 docs/aliyun-deploy.md（本机 build → save → scp → 服务器 load）
```

## 架构

### 后端分层（`server/`，module `github.com/afine907/zhihu-exploration-card/server`）

```
transport/http (Gin 路由/中间件) → service (today / card / trajectory) → store.Repo 端口
                                                                          ├─ store/postgres（生产）
                                                                          └─ store/sqlite  （测试/单机）
domain：纯实体、枚举、错误，不依赖 Gin/DB
```

- **端口/适配器**：`internal/store/store.go` 定义唯一的 `Repo` 接口，`postgres` 与 `sqlite` 两套实现；service 与 transport 只依赖端口，换库不改上层。SQLite 用纯 Go 驱动（真实 SQL/唯一约束/事务），不是 mock。
- **装配**：`cmd/api/main.go` 的 `buildStack` 按 `STORAGE` 选适配器，并把会话与幂等存储一起切换：PG 模式用 `NewPGSessionStore` / `NewPGIdemStore`（多副本、重启不丢），SQLite 模式退化为进程内实现。
- **迁移**：PG 适配器在启动时执行内嵌 schema + 幂等 `schema_migrations`（`internal/store/postgres/repo.go`）。
- **种子**：`internal/seed` 在 `SEED=true`（默认）时装载 **60 张双语插画预置卡**：`NO.101–115` 保留原卡号/中文正文与全部用户记录，只补写 `editorial_en` 英文区块（`card_blocks.seq=90`）；`NO.081–095`（刊号 16–30）与 `NO.201–230`（刊号 31–60）整卡插入。若当前池是预置顺序（无 `priority=1` 卡），把池原地扩到 60；若是 curator 编排则只补内容、不写池。启动时先清理旧版演示卡（`NO.039–061`）及其抽卡/阅读/收藏/投票/评论记录（用户与会话保留），清理只认卡号区间。

### 前端（`web/`，React 18 + TS + Vite + Tailwind）

- 路由页面在 `src/pages/`，抽卡状态机在 `src/features/today/`，API 契约与 HTTP 客户端在 `src/api/`。
- **同源设计**：`src/api/client.ts` 的 `BASE` 固定为相对路径 `/api/v1`，统一解包 `{code,message,data,traceId}`。因此前端产物可以交给 Nginx 反代、也可以由 Go 的 `WEB_DIR` 直接托管，构建期不需要注入域名，也没有 CORS。
- `uuid()` 有非安全上下文兜底：纯 HTTP 下 `crypto.randomUUID` 不存在，新增「生成 ID」逻辑时务必复用它，不要直接调 `crypto.randomUUID()`。
- 类型检查与测试由 `npm run build` / `npm test` 覆盖；组件测试在 `src/**/__tests__`，setup 在 `src/test/setup.ts`。

### 部署形态

**两个部署目标，按人群分流：**

1. **国内入口（评委/大陆访客）：腾讯云 CloudBase 云托管**，单容器同源形态，
   数据库用 Neon 免费版。**发版一律走 `docs/cloudbase-runbook.md`**，一条命令完成。
2. **海外/兜底：阿里云 104 服务器 `47.253.141.104`（http://47.253.141.104:8088）**，
   Docker Compose 三容器形态，手册见 `docs/aliyun-deploy.md`。

CloudBase 侧要点：

- 根 `Dockerfile` 把前端 dist 与 Go 二进制打进同一镜像（`WEB_DIR`/`PORT`），同源托管，
  不需要 Nginx 反代和 CORS。**不要**拆成「静态托管 + 独立 API」。
- 环境变量 `--env-params` 是**整包覆盖**；非交互部署要 `printf '\n'` 跳过灰度提问；
  CLI 失败时退出码也可能是 0，必须看输出。
- Windows Git Bash 必须 `export MSYS_NO_PATHCONV=1`，否则 `/app/web` 会被转成
  `C:/Program Files/Git/app/web`，首页 404；`.env` 里的 DSN 也必须加双引号（含 `&`）。
- 跨境数据库必须放宽 `REQUEST_TIMEOUT`（默认 3s 会掐断首查，见 runbook 第 7 节）。
- CloudBase 微型规格的托管 PostgreSQL **无法被云托管直连**，所以数据库用 Neon。

104 侧要点：

- `deploy/server.Dockerfile` + `deploy/web.Dockerfile` + `deploy/compose.yaml`：三容器（db/api/web）。Nginx 托管 SPA 并把 `/api/`、`/readyz` 反代到 `api:8080`。服务器目录 `/opt/zhihu-exploration-card/`。
- 发布流程：本机 build → `docker save` → `scp` → 服务器 `docker load` → `up -d --no-build --force-recreate`。服务器上不要构建、不要 `pull`（镜像标签是 `:local`，compose 的 `build.context` 在服务器不存在）。
- **Nginx upstream 只在启动时解析**：单独重建 api 容器后 nginx 会指向旧 IP 而 502。更新 API 时必须连带重建 web（`up -d --force-recreate`），或改 nginx 用变量 + Docker DNS resolver。
- 服务器只应把 web 端口对外；api/db 的宿主机端口只绑 `127.0.0.1`。

## 关键业务不变量（改代码前必须知道）

- **业务日切是 Asia/Shanghai 自然日 00:00**（`service/today.BizDateAt`），产品明确要求从早期的 04:00 改为 0 点。演示可用 `FIXED_NOW` 冻结时钟。
- **抽卡幂等**：写接口依赖 `Idempotency-Key`（前端按「一次点击」生成并复用重试）。连抽模型下不能再用「同日已抽即成功」做兜底，否则会把合法连抽误判为重复，或网络重试扣两张卡。
- **发牌靠唯一约束 + 有界重试**：`uk_draw_user_date_card_idx (user_id, biz_date, card_id)` + 已读排除，不引入分布式锁；顺序按 `hash(userID, 业务日)` 对当日池确定性洗牌（`service/today/deal.go` 的 `dealOrder`），同一用户当天稳定、不同账号不同，不能退回「全站按 seq 顺序发牌」。
- **预置卡优先**：`cards.priority` 0=预置、1=Agent；`dealOrder` 先按 priority 分组（预置整组在前），组内再按 `(userID, bizDate)` 洗牌。新增内容源时必须设置 priority，否则会混进预置组。
- **未抽到的卡绝不能泄露正文或真实卡号**：卡背 `NO. ???`；在池中但未抽到返回 `40302`，防止卡号枚举。
- **生产环境同源校验**：`APP_ENV=production` 且 `ALLOWED_ORIGINS` 为空时，所有写请求一律拒绝（防止「忘配 = 不校验」）。反代后 Origin 是浏览器地址栏的站点源。
- **Cookie**：`COOKIE_SECURE` 默认 true；纯 HTTP 部署必须显式设 false，否则浏览器丢弃会话 Cookie。
- **日更编排**：`daily_pool` 唯一键已是 `(biz_date, card_id)`，同一张卡可以跨天复用；`DailyPool` 回退到最近一期。每日池由 `cmd/curator` 生成：预置卡（priority=0）5 张 + Agent 卡（priority=1）补足 20 张；`SEED=true` 时若当日池含 priority=1 的卡，`seed.Load` 会跳过池写入，不覆盖 curator 编排。
- **动效不可由应用内调整**：今日页没有「减弱动态 / 跳过动画」入口，抽卡演出固定 **1.6s**（连抽 4s 内自动压到 1s，见 `web/src/lib/motion.ts` 的 `DRAW_TIMELINE`）；只跟随系统 `prefers-reduced-motion` 降级。页面/抽卡/阅读 Overlay 的过渡统一由 Motion 驱动（`web/src/lib/motion.ts` + `MotionConfig reducedMotion="user"`），**冲击层（闪白/冲击波/粒子）例外，用 CSS 关键帧**：Motion 的 keyframes 数组在「挂载即播放」的元素上会直接跳到末帧。
- **卡面展开轻提示**：三个圆点与渐变粗细的向下箭头使用原生 Web Animations API 循环（约 3 秒），避免当前 Motion 在挂载 SVG 关键帧循环时直接落到末帧。该提示打开阅读时取消动画、返回时重建，系统减弱动态时静止；抽卡和阅读页的页面过渡继续使用 Motion。
- **再抽卡收进轨迹**：`CardFlight` 使用原生 Web Animations API，在 body portal 中保存上一张卡的视觉快照，快速缩略后滑向当前可见的轨迹 SVG；抵达事件触发导航变色回应。不得为了动效多发抽卡请求或新建轨迹。窗口切换、阅读打开、请求失败与卸载时清理副本；沿用原幂等重试和翻卡时间轴，系统减弱动态时不飞行。
- **新卡必须在翻面结束前挂载**：`useDrawRitual` 在接口一返回就 `setToday`，但相位保持 `flipping` 直到演出走完；否则翻转揭晓的是一张空白占位卡。
- **阅读页是 Overlay**：`/today/reading/:cardNo`、`/cards/:cardNo` 通过 `location.state.background` 叠在壳布局上，底下的今日页保持挂载；深链进入时以 `/today` 为底图。
- **游客免费额度 3 张**：`domain.GuestDrawLimit`，由两套 store 的 `DealDraw` 在同一个事务里连同每日 10 张一起强制（并发突破不了）；`/today` 下发 `guestDrawLimit` 并把 `remaining` 收敛到 3，第 4 张返回 `403/40304`。登录时 `MergeGuestInto` 会搬走游客的抽卡记录，额度随即恢复为每日 10 张——改额度、改合并语义、改绘制引导前先看这条。
- **合并是并集，不按每日额度截断（已确认的产品决策）**：「登录抽满 10 张 → 登出 → 换 deviceId 当游客 → 再抽 3 张 → 登录」这种极端路径下，正式账号当天会超过 10 张。宁可超额，也不让用户刚抽到的卡在登录后消失；由 `TestMergeKeepsAllGuestDrawsEvenOverDailyLimit` 钉住。**不要**在 `MergeGuestInto` 里加额度截断当成「修 bug」。
- **知乎 OAuth 登录回位**：`authorize` 接收 `?returnTo=`（只放行站内相对路径，`safeLocalPath` 防开放重定向），写一次性 Cookie `ec_zhihu_return_to`（**`Path=/`**，因为生产登记的 redirect_uri 只有站点源，回调落在 `/`），回调 302 回原处；不带时默认 `/today`。
- **知乎 OAuth**：凭证默认内置于 `internal/zhihu/config.go`，环境变量优先。内置 App Key 为空，因此 `OAuthReady=false` 时登录入口会返回 503；回调地址留空时按请求 Host + `X-Forwarded-Proto` 推导，且必须与开放平台登记值完全一致。Nginx 的 `proxy_set_header Host $host` 会丢掉非默认端口，需要时改用 `$http_host` 或显式 `ZHIHU_OAUTH_REDIRECT_URI`。

## 工程约定

- 代码注释、文档、提交信息以中文为主，与现有风格保持一致。
- 仓库强制 LF（`.gitattributes`）；Windows 下注意不要提交 CRLF，否则 gofmt 会判整文件未格式化。
- 测试与实现同包/同目录（`*_test.go`），TDD 用例会覆盖并发发牌、幂等重放、事务合并、进度单调性等真实 SQL 语义。
- 设计细节见 `docs/tech-design.md`、接口与知乎接入见 `docs/zhihu-oauth.md`、部署见 `docs/aliyun-deploy.md`；README 里有完整的运行方式与环境变量表。CloudBase 文档（`docs/cloudbase-deploy.md`）已停用，不要按它部署。

## 执行纪律（网络 / 长任务 / 止损）

2026-12-09 复盘：一个回合 125 分钟里 107 分钟是等待和重试——HTTPS 推送卡 61 分钟、单次模型调用卡 16 分钟、GitHub API 推送重试 7 分钟。以后按下面执行：

- **GitHub 推送只用 SSH**（`git@github.com:...`）或 `gh`：本机 `https://github.com` 常 408/连接重置，走 7897 代理也不行，`http.postBuffer` 无效。20MB 级推送（180 张 webp + 大 JSON）拆批：先推代码/文本，再推二进制资产；fetch/push 用 `C:/Program Files/Git/bin/git.exe`（2.51.1），WinuxCmd 的 git 会删远端 ref。
- **后台 job 不要 `wait: true` 死等**：先 60–120s 短等，再轮询 `job_output`；部署/推送/构建用后台 job，等待期间并行做别的事，单个调用超过 5 分钟就重新评估策略。
- **网络失败最多重试 1 次**：换通道（SSH/直连/代理）而不是原地重试；同一命令连续失败两次就停下来汇报。
- **安全网拦截直接问**：`~/.ssh/*` 路径、`GIT_SSH_COMMAND`、`git reset --hard`、`git branch -D`、`git checkout --` 等被拦截时不要换写法绕过，直接说明并让用户决定（104 走 `/ssh-104` 技能）。
- **长任务先报预估耗时**：CloudBase 部署约 8–9 分钟（构建+上传+灰度确认），104 发布约 10 分钟；先说明再执行。
- **回合拆小**：改代码 / 跑测试 / 推送 / 部署 / 线上验收分回合做，避免一个回合塞 170+ 步；中止时也能保留已完成的部分。
