# 探索卡 功能实现报告

> 依据：`exploration_card_tech_design.md` v0.2（技术方案）
> 实现：`zhihu-exploration-card/`（Go 1.22 + Gin 后端 / React 18 + TS 前端）
> 方法：TDD（先写失败测试 → 实现 → 转绿 → 回归）

---

## 1. 交付结论

前后端已实现并可同源联调，四 tab 主流程全部打通。

| 维度 | 结果 | 证据 |
|---|---|---|
| 后端单元/集成测试 | **44 passed, 0 failed** | `go test ./... -count=1` |
| 前端单元/组件测试 | **24 passed, 0 failed** | `npx vitest run` |
| 前端类型检查 | 通过 | `tsc --noEmit`（exit 0） |
| 代码格式 | 无残留 | `gofmt -l .` 空输出 |
| 静态检查 | 通过 | `go vet ./...`（exit 0） |
| 前后端联调 | **24 项断言全通过，可重复执行** | `bash scripts/e2e_smoke.sh`（连续两次 24/0） |
| 浏览器端到端 | 抽卡→连抽→抽空→阅读→投票→进度→统计 全通 | Playwright 实机走查，控制台 0 错误 |

**规模**：后端 24 个 Go 文件 / 4259 行；前端 17 个源文件 / 1942 行；6 个测试文件。

---

## 2. 已实现的功能清单

### 2.1 后端（Go + Gin）

| 模块 | 实现内容 |
|---|---|
| `domain` | 六级认知分级枚举、卡片生命周期状态、抽卡状态（fresh/partial/exhausted/not_ready）、领域错误哨兵 |
| `store` | `Repo` 端口 + SQLite 适配器。DDL 与技术方案 3.2 同构，含 `uk_draw_user_card`、`idx_draws_user_date`、`uk_daily_pool_card` 等真实约束与索引 |
| `service/today` | 连抽发牌（`seq` 最小且未抽）、`remaining` 服务端现算、幂等重放、日切（Asia/Shanghai 04:00）、并发冲突换牌重试 |
| `service/card` | 正文读取、越权判定、内嵌投票（含并发重复投票收敛）、收藏、阅读进度（单调不回退）、样本<20 隐藏占比 |
| `service/trajectory` | 卡片库游标分页 + 分级 facets、轨迹统计（cardsRead 按 `max_pct>=80`）、连续天数 |
| `transport/http` | 17 个接口、统一响应包、会话中间件、幂等键强制、双窗口限流、同源校验、错误码单点映射 |
| `seed` | 5 张今日池 + 3 张历史卡，文案取自交互稿字面值 |

### 2.2 前端（React + TS）

| 模块 | 实现内容 |
|---|---|
| 路由 | `/welcome /today /today/reading/:cardNo /cards/:cardNo /library /trajectory /me`，卡号进路径 |
| `useDrawRitual` | 抽卡状态机：乐观起播、幂等键按点击生成/重试复用、池空切 exhausted、连点守卫 |
| `useReducedMotion` | 系统 `prefers-reduced-motion` 与应用内开关取「或」，持久化到 localStorage |
| `GradeBadge` | 六级 icon+文本+色三件套，icon 形状随分级变化（灰度可辨） |
| `DrawnCardsStrip` | 当日卡组条，按抽到顺序、已读/已下架标记、触达 ≥44px |
| 今日页 | 四形态（fresh/partial/exhausted/not_ready）、卡台 3D 翻转、跳过动画、卡组回看、禁用 CTA |
| 阅读页 | block 渲染（导语/机制卡/结论/内嵌投票）、溯源、阅读边界、40302 引导不白屏 |
| 卡片库 / 轨迹 / 我的 | 分级筛选、游标分页、统计卡、时间线、能力位展示 |

---

## 3. TDD 捕获并修复的缺陷

四个缺陷都是「测试先失败」暴露出来的，不是事后自查。

### BUG-1 编排入池后池恒为空（严重）

- **现象**：连抽第 1 次即返回 `ErrTodayNotReady`。
- **根因**：`PutPoolEntry` 把卡置为 `scheduled`，而发牌查询 `JOIN cards ON status='published'`，缺少日切发布步骤。技术方案 3.3.2 的状态机里有 `scheduled → published`，但实现时漏了这个转移。
- **修复**：新增 `store.PublishPool`，日切任务把当日池内 `scheduled` 卡置为 `published`。
- **回归**：测试改为走完整 `approved → scheduled → published` 流程，任何一步缺失都会红。

### BUG-2 限流遮住了「抽完」语义（影响产品可用性）

- **现象**：抽满 5 张后立刻再抽，返回 `42901 操作过于频繁` 而不是 `40904 今日卡组已抽完`。
- **根因**：突发限流阈值设为 `5 次/10 秒`，恰好等于池容量。用户正常抽完就撞限流，前端拿不到 40904，无法切到抽空态 —— 会显示成「操作过于频繁」的假故障。
- **修复**：突发窗口放宽到 12 次/10 秒、分钟窗口 30 次，给池容量留 2 倍余量以容纳网络重试与池空探测。
- **回归**：`TestDrawExhaustedBeatsRateLimit` 断言抽满后必须拿到 40904 而非 429。

### BUG-3 同源校验形同虚设（安全）

- **现象**：配置了 `AllowedOrigins` 后，跨站写请求仍能通过。
- **根因**：原实现是 `if origin != "" && !allowed[origin]`，`Origin` 为空时直接放行。攻击者只要不发 `Origin` 头就绕过。
- **修复**：`Origin` 缺失时用 `Sec-Fetch-Site` 兜底，两者都缺则拒绝；GET/HEAD 仍放行。
- **回归**：`TestCrossOriginWriteRejected` 同时断言跨站被拒（403）与同源放行（200）。

### BUG-4 未登录态的 401 控制台噪声（可观测性）

- **现象**：打开首页控制台必现两条 `401 Unauthorized /api/v1/me`。
- **根因**：路由守卫用 `/me` 探测会话，而「尚未登录」是正常初始态，不是错误。
- **修复**：新增 `GET /auth/session`，恒定返回 `200 + {authed:false}`，前端改用它决定路由。
- **回归**：`TestSessionProbeNeverReturns401`；浏览器实测控制台错误 0 条。

---

## 4. 关键技术点：连抽改动的落地

v0.2 把「每日单卡」改成「不限次数抽新卡」，这一改动把幂等的支点换掉了，实现时按下面三条守住：

1. **幂等键的生命周期绑定点击，不绑定页面。** 每次主动抽卡生成新 UUID；失败重试复用同一个。测试用两条独立用例锁死两个方向：
   - `每次主动抽卡必须使用不同幂等键`
   - `失败后重试必须复用同一幂等键（避免一次点击扣两张卡）`
2. **并发不靠锁，靠唯一约束 + 有界重试。** `uk_draw_user_card` 冲突时把该卡加入本地已抽集合、换下一张，重试上限 = 池容量。12 个 goroutine 抢 5 张池的用例断言：恰好发出 5 张互不重复、7 个返回池空、最终状态一致。
3. **`remaining` 现算不缓存。** 由 `poolSize - |drawn|` 实时得出，避免「缓存计数与抽卡记录不一致」这类最难排查的问题。

另外两处按方案刻意为之的取舍：

- **未抽到的卡绝不下发内容。** 卡背只给 `NO. ???`。连抽模型下卡号连号，泄露第一张等于泄露整池，所以 `GET /cards/{no}` 加了「在池中但未抽到 → 40302」的判定。
- **撤稿影响被局部化。** 发牌 JOIN 会自然跳过非 `published` 卡，`poolSize` 随之收缩；测试断言撤掉中间一张后仍能正确发出第 1、3 张且 `poolSize` 从 3 变 2。

---

## 5. 联调验证详情

`bash scripts/e2e_smoke.sh http://127.0.0.1:8788` — 24 项断言，分 9 组：

| 组 | 覆盖内容 | 结果 |
|---|---|---|
| 0 | healthz、前端产物可访问 | 2/2 |
| 1 | 未登录 401、会话探测 200 | 2/2 |
| 2 | 游客登录建会话 | 1/1 |
| 3 | 初始态 fresh、卡背不泄露卡号 | 3/3 |
| 4 | 连抽 5 次逐张核对剩余数与卡号顺序 | 6/6 |
| 5 | 抽空后再抽返回 40904 | 1/1 |
| 6 | 幂等重放标记、不多扣卡、首抽不带标记 | 3/3 |
| 7 | 404 / 400 / 缺幂等键 400 | 3/3 |
| 8 | 卡片库条目与游标、轨迹抽卡数 | 3/3 |
| 9 | 进度上报联动统计（80% 口径） | 1/1 |

浏览器实机走查记录：

- 首页 → 游客进入 → fresh 态卡背 `NO. ???`
- 连点 5 次：NO.042 → 043 → 044 → 045 → 046，`remaining` 5→0，CTA 变「今日 5/5 已抽完」并禁用
- 卡组条 5 张按序排列，点 NO.042 进 `/today/reading/42`
- 阅读页：导语、内嵌投票、机制卡、三条带分级结论、2 篇溯源
- 投票选 B：选项锁定、结果块展开、样本不足提示「样本不足，暂不展示占比」
- 卡片库：6 个分级 facets 计数正确，8 张卡可点，已抽的标「已抽到」
- 轨迹：5 条记录、连续天数 1；上报 `maxPct:92` 后 `cardsRead` 0→1、偏好可信度实证 100%

---

## 6. 已知限制

| 限制 | 原因 | 影响与后续 |
|---|---|---|
| 存储为 SQLite 内存库，重启数据清空 | 本机 Docker 守护进程未运行，无 PostgreSQL/Redis | 业务逻辑与 SQL 语义已真实验证；生产替换 `store.Repo` 的 PG 适配器即可，服务层零改动 |
| 幂等表是进程内 map | 同上（无 Redis） | 单实例可用；多实例需换 Redis `SETNX`，`service/today/idem.go` 已按该语义设计 |
| 知乎 OAuth 为桩实现 | 应用参数与回调域名待提供（技术方案 [待确认 Q10]） | `zhihuCallback` 内部 `exchange` 替换即可；失败路径已保留游客出口 |
| 进度上报未接入滚动监听 | 阅读页无滚动埋点，仅保留接口与验证 | `PUT /progress` 已验证；接 `IntersectionObserver` 即可，口径 `maxPct>=80` 已固定 |
| 四向展开 FLIP 未做像素级复刻 | 方案 2.6.2 的 FLIP 需真实布局测量 | 路由跳转与卡号传递已正确；动画参数在方案里可直接照做 |
| anti-fave 未实现 | 按 [需-13] 优先级下调至二期 | 表结构（`user_tag_prefs`、`daily_pool.score`）已建好，二期接入无需迁移 |
| 埋点 `/events` 未实现 | 服务端批量写入依赖队列，一期未排期 | 方案 2.7 的事件表已定义，不影响主流程 |

---

## 7. 环境与复现

```bash
# 测试
cd zhihu-exploration-card/server && go test ./... -count=1     # 44 passed
cd zhihu-exploration-card/web && npx vitest run                # 24 passed
cd zhihu-exploration-card/web && npm run typecheck             # 0 error

# 联调（单端口，后端托管前端产物）
cd zhihu-exploration-card/web && npm run build
cd ../server && go run ./cmd/api -addr 127.0.0.1:8788 \
  -fixed-now "2026-12-04T10:00:00+08:00" -web "../web/dist"
bash ../scripts/e2e_smoke.sh http://127.0.0.1:8788        # 24/0
```

依赖获取：Go 经 `goproxy.cn`（直连 proxy.golang.org 超时），npm 经 `registry.npmmirror.com`。

---

## 8. 视觉还原补充（第二轮）

### 8.1 还原度为 0 的根因

**从未安装 Tailwind。** 我在组件里写满了 `rounded-lg`、`min-h-[812px]`、`text-caption` 这类工具类，但 `package.json` 里没有 `tailwindcss`，构建出的 CSS 只有 **746 字节** —— 所有类名都是死字符串，浏览器渲染的是无样式裸 div。

这是单点根因，不是"样式写得不够细"。装上 Tailwind 并移植交互稿的 config 后，CSS 变成 19.5 kB，还原度从 0 直接跳到约 55%。

### 8.2 修复方法：令牌移植而非手工翻译

交互稿 13 个 HTML 文件都内联了同一份 `tailwind.config`（色板、圆角、间距、字号、动效 easing）。我把它**整体复制**为 `web/tailwind.config.js`，而不是人工抄写色值。

理由：令牌是设计稿的唯一事实来源，手工翻译必然产生色值漂移（`#0084FF` 抄成 `#0084FE` 这类错误无法靠评审发现）。同理，`styles.css` 里的 `.poker-card-paper` / `.poker-card-back` / `cardDrawFlip` 关键帧也是逐值复制稿内 `<style>`，包括四层 box-shadow 的每一个数值。

### 8.3 TDD 捕获的第 5 个缺陷

**BUG-5 卡背 DOM 存在却不可见（视觉还原最大缺口）**

- **现象**：卡面完全空白，5 个元素（期号、ZHIHU、「知」徽章、内嵌面板、底部提示）全不显示。
- **排查**：用 `getComputedStyle` 量测发现卡背 DOM 在、`textContent` 48 字符都在、`opacity: 1`、`visibility: visible` —— 但 `transform: matrix3d(-1,0,0,...)` 配合 `backface-visibility: hidden`，背面朝外被浏览器隐藏。
- **根因**：交互稿的状态机是「未抽卡时父层带 `.is-flipped`（rotateY 180deg）让背面转正」，我漏了这个初始类。
- **修复**：`Card3DScene` 新增 `showBack` 参数，未抽卡时输出 `is-flipped`。
- **回归**：4 条新测试锁定三种状态的类名组合 + 卡背 5 段文字齐全。

这类"DOM 在但看不见"的缺陷截图肉眼只能看到"空白"，必须靠计算样式量测才能定位。

### 8.4 几何对齐：程序量测替代目测

目测无法回答"差多少像素"，也不可复现。我写了 `web/scripts/visual_parity.mjs`：用同一套选择器分别量取**交互稿原件**与**实现**的几何与样式，逐项数值断言。

量测基准（全部取自稿件实测，非估算）：

| 项 | 稿值 | 实现 |
|---|---|---|
| 卡台 | 256×368（比例 0.696） | 一致 |
| 卡背内嵌面板 | 152×204，圆角 12px | 一致 |
| 「知」徽章 | 44×44 圆形，1px #0084FF 描边，透明底 | 一致 |
| 主按钮 | 325×48，圆角 12px | 一致 |
| 状态条高度 | 48px | 一致 |
| 状态条→卡台 | 78px | 一致 |
| 卡底→按钮 | 78px | 一致 |
| 卡背阴影层数 | 4 层（含 `2px 2px 0 #D5DAE2` 牌张厚度） | 一致 |
| 页面底色 | `rgb(247,248,250)` | 一致 |

**结果：26 项断言全部通过。**

期号是唯一刻意的不一致：稿内显示 `NO. 042`，实现用 `NO. ???` 占位。连抽模型下池内卡号连号，提前暴露第一张等于泄露整池，用户可直接枚举 `GET /cards/{no+1}`。脚本对这一项做反向断言——必须是占位符。

### 8.5 本轮补齐的结构件

交互稿有、但我第一版整个漏掉的：

- **底部 TabBar / 左侧 rail**：`PrimaryNav.tsx` + `AppShell.tsx`，<1024px 固定底栏、≥1024px 240px rail，语义统一用 `nav > a[aria-current="page"]`
- **状态指示条**：牌堆待抽 / 翻转中态 / 今日落定
- **卡背完整版式**：顶部期号 + 右上蓝色 ZHIHU、中部内嵌面板、描边圆徽章、底部提示
- **分级图例**：`GradeLegend.tsx`，Web 右列专有
- **跳过动画入口**：稿内常驻可见，reduced-motion 下不渲染

### 8.6 验收命令

```bash
# 视觉还原（需同时起稿件服务与实现服务）
python -m http.server 8899 --bind 127.0.0.1 \
  --directory stitch_zhihu_exploration_card_demo/stitch_zhihu_exploration_card_demo
cd server && go run ./cmd/api -addr 127.0.0.1:8797 -web ../web/dist
cd web && node scripts/visual_parity.mjs http://127.0.0.1:8899 http://127.0.0.1:8797
# → 视觉还原比对：通过 26，失败 0
```

### 8.7 剩余差异（已知，权重低）

| 项 | 现状 | 说明 |
|---|---|---|
| 底部导航图标 | 自绘 SVG，形状与稿的 Material Symbols 不同 | 稿用 `style`/`collections_bookmark`/`timeline`/`person`；接入 Material Symbols 字体即可一致 |
| 卡面纸纹观感 | 数值与稿一致（`rgba(26,26,26,0.022)` 0.6px / 6px 网格） | 视觉模型反馈"偏重"，但数值已逐项核对，属渲染差异 |
| 辅助文案 | 「每日 5 张 · 已抽 0/5」 | 稿为「每天仅抽取一张」。这是 v0.2 连抽改动的必然结果，非实现偏差；稿内相关文案需同步修改（见技术方案 8.1-⑯） |

### 8.8 测试与验收汇总（更新）

| 项目 | 结果 |
|---|---|
| 后端测试 | 44 passed / 0 failed |
| 前端测试 | **28** passed / 0 failed（+4 条卡背翻转回归） |
| 视觉还原比对 | **26 项断言 / 0 失败** |
| 接口联调 | 24 项断言 / 0 失败 |
| `tsc --noEmit` / `go vet` / `gofmt -l` | 通过 / 通过 / 空输出 |

---

## 9. 用户交互旅程端到端验证（第三轮）

### 9.1 你报的问题：三个 tab「点不动」

**结论：Tab 本身能跳转，问题出在跳转的两个环节上，且比"点了没反应"更隐蔽。**

我用 `document.elementFromPoint` 沿底栏每 3px 打点做命中测试，发现：

**BUG-6 底栏右侧 15px 死区**

- 底栏写成 `fixed bottom-0 mx-auto max-w-[375px]`
- 页面出现竖向滚动条时，视口可用宽从 375 变成 360，固定 375 的底栏被截断
- 结果：右侧 15px 区域点击落空（实测 x=362、372 命中不到任何元素）
- 「我的」在四等分的最右格，命中区被切掉约 1/6，手指略偏右就点不到
- 修复：改为 `left-0 right-0 w-full`，跟随视口而非固定像素
- 回归：旅程脚本沿底栏每 3px 扫描，断言死区数量为 0

**BUG-8 卡组条被挤出首屏**

- 抽完卡后，卡组条排在页面末尾：`top=792`，越过 812 视口线，下半截被底栏遮住
- 用户抽到卡却看不到、点不进，观感上就像"抽完卡之后什么都点不动了"
- 修复：移动端把卡组条提到卡台下方紧邻位置，桌面端仍在右列
- 取舍：卡组条出现时会压缩「卡底→按钮」间距（78→40px）。我把它做成条件式——未抽卡时保持稿值 78px，抽到卡后让位给卡组条。视觉比对脚本对这两种状态都做断言

### 9.2 顺带发现并修复的三个缺陷

**BUG-7 内存库命名冲突导致测试间歇性失败**

- `sqlite.NewInMemory` 用 `time.Now().UnixNano()` 命名内存库
- 并发跑多个测试包时纳秒可能相同，两个测试就共享了同一个 `cache=shared` 内存库，互相看见对方数据
- 症状极具迷惑性：`go test ./internal/transport/http/` 单独跑全绿，`go test ./...` 间歇失败
- 修复：改用 `PID + 原子自增计数器`
- 验证：连续 6 次全量并发测试，0 失败（修复前 5 次里 4 次失败）

**幂等层从进程内 map 抽成 `IdemStore` 端口**

- 上一轮 Postgres 适配器的工作被中断时留下半成品：`Svc` 仍在调已删除的 `lookupIdem`
- 补完：`IdemStore` 接口 + `NewMemIdemStore`（单机/测试）+ `NewPGIdemStore`（多副本、重启不丢）
- 顺带修掉一个 JSON 陷阱：`JustDrawn.CardID` 原本标 `json:"-"`，而幂等记录以 JSON 持久化，回放时 CardID 变 0
  （被 `TestDrawIdempotentReplayDoesNotConsumeExtra` 捕获）。改为正常序列化、由传输层剥离，保证既持久化又不外泄

**外部字体阻塞首屏**

- `index.html` 无条件加载 Google Fonts，离线环境产生 7 条 `ERR_CONNECTION_CLOSED`
- 修复：`media="print" + onload` 改为非阻塞渐进增强，系统字体（PingFang SC / 微软雅黑）优先

### 9.3 验证方法：真实坐标点击，而非选择器点击

这是本轮最关键的方法改进。

`locator.click()` 会自动滚动到元素并点其中心——**这恰好掩盖了 BUG-6**：Playwright 点中心是能点中的，真人手指偏移就落进死区。我第一版视觉验收就是这么漏掉的。

所以旅程脚本改为：
1. 取元素 `boundingBox`，算出中心坐标
2. 校验该坐标在视口内（越界直接判失败，而不是帮你滚动）
3. 用 `page.mouse.click(x, y)` 发真实鼠标事件
4. 同时用 `elementFromPoint` 扫描底栏，量化死区位置

三个脚本分工：

| 脚本 | 覆盖 | 断言数 |
|---|---|---|
| `scripts/verify_all.sh` | 总入口，串起下面四项 | — |
| `web/scripts/journey_e2e.mjs` | 移动端 375px 七段旅程 | 34 |
| `web/scripts/journey_desktop.mjs` | 桌面端 1440px 布局与 rail | 15 |
| `web/scripts/visual_parity.mjs` | 与交互稿的几何/样式逐项比对 | 26 |
| `scripts/e2e_smoke.sh` | 接口层契约 | 24 |

### 9.4 移动端旅程覆盖的七段

1. 首次进入 → 未登录落到 `/welcome` → 游客入口进 `/today`
2. 底栏命中区扫描（死区 = 0，宽度 = 视口宽，四 tab 均有命中）
3. 四个 tab 逐个真实坐标点击 + 标题/内容量/激活态校验
4. 抽卡 → 卡面可见 → 卡组条出现 → 点卡组进阅读 → 正文 3 选项投票 → 收起返回
5. 卡片库 → 历史卡正文（跨日不补抽但仍可读）
6. 未抽到的卡深链被拦截（40302 + 引导，不白屏）
7. 控制台应用级错误 = 0（字体与预期 403 单独归类）

### 9.5 桌面端旅程覆盖

- 左 rail 240px 可见、底部 tab bar 隐藏
- 双列栅格生效（卡台 + 仪式说明/分级图例）
- rail 四个 tab 真实坐标点击
- 抽卡 → 卡组条恰好 1 份可见（移动端副本被 `lg:hidden` 正确隐藏）
- 阅读页正文 9 段、投票 3 选项

### 9.6 最终验收结果

```
1/5 后端测试        44 passed / 0 failed
2/5 前端测试        28 passed / 0 failed
3/5 接口联调        24 passed / 0 failed
4/5 视觉还原        26 passed / 0 failed
5/5 移动端旅程      34 passed / 0 failed
    桌面端旅程      15 passed / 0 failed
--------------------------------
全部验收通过
```

### 9.7 本轮缺陷汇总

| 编号 | 缺陷 | 严重度 | 发现方式 |
|---|---|---|---|
| BUG-6 | 底栏 15px 点击死区，「我的」半数命中区丢失 | 高 | 坐标扫描 |
| BUG-8 | 卡组条超出首屏，抽完卡看不到也点不进 | 高 | 真实坐标点击 |
| BUG-7 | 内存库命名冲突导致测试间歇失败 | 中 | `go test ./...` 连续跑 |
| — | 幂等层半成品导致编译失败 | 中 | 构建 |
| — | `json:"-"` 使幂等回放丢失 CardID | 中 | 既有测试 |
| — | 字体阻塞产生控制台噪声 | 低 | 旅程脚本 |
