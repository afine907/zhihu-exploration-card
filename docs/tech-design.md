# 探索卡 / Exploration Card —— 前后端技术实现方案

> 依据：Google Stitch 交互稿 `stitch_zhihu_exploration_card_demo/`（13 个页面 + `exploration_card_design_system.md`）
> 版本：v0.2（Q1–Q6 已答复定稿，供开发直接落地）
> 标注约定：`[稿:<页面>]` = 交互稿可追溯证据；`[需:<条目>]` = 已确认业务约束；`[假设 An]` = 本稿自行补全的假设；`[待确认 Qn]` = 需业主答复才能定稿

### 版本变更（v0.1 → v0.2）

| 决议 | 变更 | 波及章节 |
|---|---|---|
| **抽卡改为每日不限次数**，每次抽一张当日未抽过的新卡 | 去掉 `uk_draw_per_day` 唯一索引，改 `uk_draw_user_card`；`daily_schedule`（单卡排期）→ `daily_pool`（当日候选池）；今日页由「单卡」变为「卡组 + 可继续抽」；抽卡幂等不能再依赖日唯一冲突，改为 Idempotency-Key 单一来源 | 0.2、1.1–1.3、2.1–2.7、3.2–3.6、4.1–4.4、5.1–5.4、7.x、8.x |
| 游客留痕 + 登录合并 | 确认，`[假设 A3]` → `[需-12]` | 3.3.4、4.1 |
| 已读口径 `max_pct ≥ 80` | 确认，`[待确认 Q3]` → `[需-14]` | 4.2-⑦ |
| 接受兜底卡 | 确认，`[待确认 Q4]` → `[需-15]`；兜底语义由「兜底一张」改为「兜底池」 | 3.6、5.4 |
| 兼容下限按 A 档，OAuth 资质已有（细节后补） | `[待确认 Q5]` 部分关闭，OAuth 参数转 `[待确认 Q7]` | 2.7、6、7.2 |
| **anti-fave 破茧引擎优先级下调** | 从一期主路径移出；MVP 排期改人工编排 + 确定性兜底规则；`service/antifave` 保留接口与留痕字段，不实现打分 | 1.1、3.1、3.3.3、7.3、8.2 |

---

## 0. 输入基线与假设清单

### 0.1 输入材料实际到位情况

| 输入 | 状态 | 处理方式 |
|---|---|---|
| Google Stitch 交互稿 | ✅ 已到位，13 个 HTML + 设计系统 md | 作为页面结构 / 组件 / 交互状态 / 动效参数的唯一依据 |
| 用户需求文档 | ❌ 模板占位未填（`{粘贴链接/附件/正文}`） | 以「已确认业务约束」（见 0.2）+ 交互稿反推业务规则，所有反推点标 `[假设]` |
| 技术约束 | ⚠️ 模板占位未填，但已有既定技术决策 | 采用 0.2 中已确认项；其余（版本号、部署环境、第三方账号）标 `[假设]`/`[待确认]` |
| 补充说明 | ⚠️ 模板占位未填，但已有性能硬约束 + Q5 答复 | 采用 P99 < 500ms；周期按 6 周、前后端各 1–2 人、兼容下限 iOS≥15 / Android Chrome≥100 |

**结论：本稿的「页面级实现细节」证据充分，可直接开发；「业务规则与验收阈值」部分依赖 0.2 与假设，需业主回填需求文档后做一次定稿评审。**

### 0.2 已确认业务与技术约束（本方案的硬基线）

| 编号 | 约束 | 对技术方案的直接影响 |
|---|---|---|
| 需-1 | 后端 Go + Gin，前后端分离 | 后端全部 REST，无 SSR 模板 |
| 需-2 | 前端一套代码同时覆盖 Web(1440) 与移动 H5(375)，「自定义布局」= 视口自适应（流式栅格/断点/容器查询），**后端不存布局** | 单 SPA + 响应式；禁止 Schema 驱动渲染、禁止后端下发布局 JSON |
| 需-3 | 接口 P99 < 500ms（硬性） | 今日卡走缓存优先；内容正文预生成；抽卡写路径单条 upsert，无同步外部调用 |
| 需-4 | MVP 阶段，无历史行为日志 | 推荐/排序全部用可人工维护的确定性规则，不上线学习模型 |
| 需-5 | `anti-fave`「破茧引擎」：正/负向标签规则化，负向标签不再推送；环境变量只用**二十四节气 + 黄历**（天气已砍） | 需 `almanac_days` 维表 + 规则打分函数；负向标签为硬过滤 |
| 需-6 | 标签体系沿用外部内容平台（知乎）分类，不自建；负向反馈需提供「不感兴趣」理由选项 | `tags` 表存外部 tag 原值 + 本地映射；`feedbacks` 带 reason 枚举 |
| 需-7 | 知乎官方鉴权通道可用但**配额极低**（多数接口日额度个位~十位、单次≤10 条、无分页）；社区版匿名态话题/详情 401/403 | 知乎接口**不得进入线上请求链路**，只用于离线小批量采集；必须有配额守卫与断路器 |
| 需-8 | 平台接口不返回话题/标签字段、无话题枚举 → 改用「任意关键词 → 推荐问题列表」做桥接，环境变量直接映射查询词 | 采集层以 `keyword` 为输入主键，不依赖 topic_id |
| 需-9 | LLM 能力点必须固定骨架 + 槽位填充、规则阈值筛选候选、界面以**人工编选**口径呈现 | 卡片内容生产走「采集 → 槽位填充 → 规则过滤 → 人工审核 → 发布」离线流水线，线上只读已发布卡 |
| 需-10 | **每日抽卡次数不限**，每次抽一张「当日尚未抽到过」的新卡；当日候选池抽空则提示明日再来。仍然无评论、无创作工具、今日页不做无限信息流 | `user_card_draws` 唯一键改为 `(user_id, card_id)`；今日页返回「已抽卡组 + 剩余可抽数」；抽卡幂等由 Idempotency-Key 单独承担（不能再借日唯一冲突） |
| 需-11 | 每日候选池为**全站同一池**（编辑编排），不做按人实时个性化 | `daily_pool` 以 `(biz_date, seq)` 为键，全站共享；今日页缓存为单 key + 按人已抽集合 |
| 需-12 | 游客留痕，登录后合并轨迹 | 保留 `users.is_guest` / `device_id` / `POST /auth/claim-guest` 合并事务 |
| 需-13 | **anti-fave 破茧引擎优先级下调**，一期不实现打分 | 一期排期 = 人工编排 + 确定性兜底规则；`service/antifave` 只留接口与 `score_meta` 留痕字段 |
| 需-14 | 「已阅读」口径 = `reading_progress.max_pct >= 80` | 决定 `trajectory` 聚合 SQL 与进度上报频率 |
| 需-15 | 接受兜底卡策略 | 候选池为空时用兜底池填充，业务不开天窗 |
| 需-16 | 知乎 OAuth 资质已具备（应用参数与回调域名后续单独提供） | 登录链路按正式 OAuth 实现，不做长期桩；参数未到位前用配置占位 |

### 0.3 本稿自行补全的假设（需业主确认或默许）

| 编号 | 假设 | 若推翻的影响面 |
|---|---|---|
| ~~A1~~ | ~~每日卡为全站同一张~~ → 已由 [需-10][需-11] 替代：全站同一**候选池**，每日可连抽 | — |
| A2 | 业务日切 = `Asia/Shanghai` 当日 04:00:00（避免跨零点阅读被切断） | 影响 `biz_date` 计算、唯一索引、缓存 TTL |
| ~~A3~~ | ~~游客留痕与合并~~ → 已确认，见 [需-12] | — |
| ~~A4~~ | ~~昨日未抽的卡不可补抽~~ → 已由 [需-10] 替代：当日池内可连抽，**跨日不补抽**；历史卡在卡片库可直接阅读 | — |
| A5 | 会话态用 httpOnly + Secure + SameSite=Lax Cookie 承载 opaque session id（非 localStorage JWT） | 若改 Bearer JWT，前端需加 token 存储与刷新逻辑，CSRF 方案反转 |
| A6 | 部署为单集群 Docker/K8s + PostgreSQL 15 + Redis 7，单区域 | 影响 3.6 缓存与队列选型 |
| A7 | 卡片正文为**结构化区块**（非富文本 HTML），由后端下发 block 数组，前端按 block type 渲染 | 若改富文本，需 XSS 清洗管线与样式映射表 |
| **A8** | 每日候选池容量默认 **5 张**（`daily_pool` 每日 5 条，`seq=1..5`），抽完提示「今日卡组已抽完，明日 04:00 更新」 | 池容量直接决定内容消耗速率：5 张/天 = 月需 150 张，而知乎配额极低 [需-7]，这是一期最大的内容供给风险（见 7.1）。改容量只需改配置，不改表结构 |
| **A9** | 抽卡顺序按 `daily_pool.seq` **固定顺序**发牌（非随机），保证同日同池所有用户看到的第 N 张一致 | 若要求随机，需按用户 seed 洗牌（`hash(uid, biz_date)`），可实现但会让客服复现问题变难 |
| **A10** | 「今日页」只展示当日已抽卡组；跨日后昨日卡组移入卡片库，今日页重新从 0 张开始 | 若要求今日页保留连续多日卡组，则 `GET /today` 需改为按 `bizDate` 范围查询 |

---

## 1. 技术方案总览

### 1.1 架构（文字架构图）

```
┌──────────────────────── 客户端（一套代码，响应式） ────────────────────────┐
│  React 18 + TS + Vite SPA                                                  │
│  ├─ AppShell（Web: 240px 左 rail / Mobile: fixed bottom tab bar）[稿:app_shell_4_tabs_*]
│  ├─ 路由层 React Router v6（/, /today, /library, /trajectory, /me, /cards/:cardNo）
│  ├─ 服务端态 TanStack Query（today / card / library / trajectory / me）
│  ├─ UI 态 Zustand（drawPhase, reducedMotion, overlay, skipAnimation）
│  └─ 动效层 CSS 3D + FLIP（card-flip 650ms / card-expand 420ms）[稿:motion_storyboard_keyframes]
└───────────────────────────────┬────────────────────────────────────────────┘
                                │ HTTPS / JSON，Cookie 会话，统一 /api/v1
┌───────────────────────────────▼────────────────────────────────────────────┐
│  Go 1.22 + Gin  API 服务（无状态，水平扩容）                                │
│  handler（入参校验/鉴权/错误码） → service（业务/状态机/事务） → repo（SQL） │
│  横切：session 中间件、rate limit、idempotency、zap+traceID、Prometheus      │
└──────┬───────────────────────┬──────────────────────┬──────────────────────┘
       │                       │                      │
┌──────▼──────┐        ┌───────▼───────┐      ┌───────▼────────────────────┐
│ PostgreSQL  │        │  Redis 7      │      │ 事件写入（埋点/阅读）      │
│ 15（主数据）│        │ 今日卡/正文缓存│      │ 异步批量入库               │
└─────────────┘        │ 幂等键/限流   │      └────────────────────────────┘
                       └───────────────┘
┌──────────────────────── 离线内容生产（独立二进制 cmd/curator） ────────────┐
│ ① 节气/黄历维表 → 关键词映射 [需-5][需-8]（一期仅建表与导入，不参与打分）   │
│ ② 知乎官方接口采样（配额守卫：令牌桶 + 日计数 + 断路器）[需-7]              │
│ ③ LLM 固定骨架 + 槽位填充（标题/导语/结论/机制卡）[需-9]                    │
│ ④ 规则阈值过滤（来源数 ≥2、分级可判定、gradeRationale 非空）                │
│ ⑤ 人工审核后台 → cards.status=APPROVED                                     │
│ ⑥ 编排：人工把 N 张 approved 卡写入 daily_pool(biz_date, seq=1..N) [需-11]  │
│    anti-fave 打分为二期挂载点（预留 score/score_meta 字段）[需-13]          │
└────────────────────────────────────────────────────────────────────────────┘
```

### 1.2 前后端职责边界

| 职责 | 前端 | 后端 |
|---|---|---|
| 页面结构 / 断点 / 栅格 | ✅ 全权（Tailwind 配置来自设计系统 token） | ❌ 不下发布局 [需-2] |
| 动效时序（650ms 翻卡 / 420ms 四向展开 / reduced-motion） | ✅ 全权 | ❌ |
| 今日「已抽哪几张、还能抽几张」 | ❌ 不自行判定、不本地计数 | ✅ `GET /today` 返回 `drawnCards[]` + `remaining` + `poolSize` |
| 「抽卡」这一动作的事实性与发牌顺序 | 发起请求 + 播动画 | ✅ 按 `daily_pool.seq` 取下一张未抽卡，幂等落库，唯一事实来源 [假设 A9] |
| 认知分级（实证/共识/争议/推测/传说/虚构）的判定 | 只做 icon+文案+颜色映射 | ✅ 随卡下发 `grade` 枚举 |
| 日切、时区、跨日不补抽 | 只读后端 `bizDate` 与 `remaining` | ✅ [假设 A2][需-10] |
| 正文排版 | 按 block type 渲染 | ✅ 下发结构化 block [假设 A7] |
| 埋点 | 采集 + 批量上报 | ✅ 落库；anti-fave 消费留到二期 [需-13] |

**边界红线**：前端不得本地推断「今天已抽几张、还能抽几张」（刷新即丢失是 demo 的已知缺陷，见 8.1-④）；`remaining` 必须每次由后端下发，前端不得自减后当作事实。后端不得返回任何样式、尺寸、className 字段。

### 1.3 关键依赖

| 依赖 | 用途 | 风险与兜底 |
|---|---|---|
| 知乎 OAuth | 登录 [稿:zhihu_oauth_entry_*] | 资质已具备 [需-16]，具体参数待提供 `[待确认 Q10]`；失败时保留游客路径（交互稿明确「不强制登录」） |
| 知乎开放接口 | 离线采集 | 日配额个位~十位 [需-7]，必须离线 + 预生成 ≥14 天库存；连抽后库存需求放大 \(5 \times 14 = 70\) 张 [假设 A8]，是一期头号风险（7.1） |
| LLM 服务 | 槽位填充 | 固定骨架 + 人工审核，开放域错误不进线上 [需-9] |
| Noto Sans SC / PingFang SC | 中文排版 | 全量字体 >8MB，必须 `unicode-range` 分片 + 本地字体优先（见 2.7） |
| PostgreSQL / Redis | 主存 + 缓存 | 单区域，缓存击穿用 singleflight |

---

## 2. 前端技术方案

### 2.0 选型与取舍

| 决策点 | 选择 | 取舍理由 | 被否方案 |
|---|---|---|---|
| 框架 | React 18 + TS 5 + Vite 5 | 交互稿是单 SPA 四 tab + overlay 结构，无 SEO 需求（内容在 App 内消费）；团队通用度最高 | Next.js SSR：今日卡需登录态与 drawState，SSR 收益小、动效水合反而复杂 |
| 样式 | Tailwind CSS 3 + **直接移植交互稿 tailwind.config** | 交互稿已给出完整 token（色/字号/圆角/间距/动效 easing），零翻译成本，杜绝色值漂移 | CSS-in-JS：会丢掉现成 token，且运行时开销不利于 P99/首屏 |
| 服务端态 | TanStack Query v5 | 今日卡、卡片库、轨迹都是「缓存 + 失效」模型；自带 loading/error/retry 状态机，直接对应 2.5 | Redux Toolkit Query：样板更多；手写 fetch：loading/error 态会散落 |
| UI 态 | Zustand | 抽卡阶段机（idle/flipping/settled）、overlay、reducedMotion 是跨组件瞬时态，不该进 URL 也不该进 Query | Context：高频动画态会引发大范围重渲染 |
| 动效 | 原生 CSS transform/animation + 少量 FLIP | 交互稿已给精确 keyframes/easing；CSS 走合成层，移动端 60fps 更稳 | Framer Motion：为 2 个转场引入 ~40KB，且 3D backface 控制不如原生直观 |
| 响应式 | 断点 + 容器查询（`@container`），一套组件双端 | [需-2] 明确「随视口自适应」而非两套代码 | 双端两套代码：交互稿本身是「双端同构导航」[稿:app_shell_4_tabs_web] |

> ⚠️ 交互稿用 `https://cdn.tailwindcss.com` 运行时编译（13 个文件全部如此）。**生产必须换为构建期 Tailwind**，运行时 CDN 编译会带来 FOUC 与 >300ms 首屏阻塞，与 [需-3] 冲突。

### 2.1 路由与页面结构

```
/                         → RouteGuard 决策：已有会话 → /today；无会话 → /welcome
/welcome                  → 登录/游客入口页          [稿:zhihu_oauth_entry_mobile|web]
/auth/zhihu/callback      → OAuth 回调中转（loading-only 页）  [假设：交互稿缺此页，见 8.1-①]
/today                    → 今日页（抽卡仪式 + 当日卡组）      [稿:today_draw_*, app_shell_4_tabs_*]
/today/reading/:cardNo    → 专题正文（四向展开，卡号在路径上）  [稿:topic_content_page_*, 4_direction_expansion_*]
/library                  → 卡片库（六级分级归档）             [稿:app_shell_4_tabs_* 占位 + mobile_h5_demo 列表]
/cards/:cardNo            → 历史卡正文（复用 ReadingView）     [需-10 跨日不补抽，但历史卡可读]
/trajectory               → 我的轨迹                          [稿:mobile_h5_demo #tab-trajectory]
/me                       → 我的（账号 + 减弱动态开关）        [稿:mobile_h5_demo #tab-profile]
*                         → NotFound
```

**关键路由决策**

1. **`/today/reading/:cardNo` 必须是真实路由，且必须带卡号。** 交互稿用 `#expanded-topic-view` 的 `.hidden` 切换 [稿:mobile_h5_demo]，导致不可分享、Android 物理返回键直接退出 App、无法深链。改为子路由后「收起」= `navigate(-1)`，返回键天然正确。
   **连抽后卡号必须进路径**：当日可能已抽 3 张，`/today/reading` 无参数时无法确定读哪一张；带 `:cardNo` 才能从卡组任意一张进入，也让「读完回卡组再读下一张」可行。
2. **四向展开动效与路由切换解耦**：用 `ViewTransition`/FLIP 记录卡片 `getBoundingClientRect()`，路由切换后在新页面以该矩形为起点做 420ms 扩张（实现见 2.6.2）。
3. **四 tab 不用 `role=tablist` 做 SPA 容器**：交互稿里 4 个 tab 是 `aria-selected` 的 tablist，但真实多路由应用应是 `nav > a[aria-current="page"]`（Web 版已这样做 [稿:app_shell_4_tabs_web]）。**统一按 `aria-current` 实现**，移动端保留视觉形态不变 — 这是交互稿双端语义不一致的收口（见 8.1-⑤）。
4. **游客可达路由**：`/welcome /today /today/reading/:cardNo /library /cards/:cardNo`；`/trajectory /me` 游客可进但展示「绑定知乎后同步轨迹」引导（交互稿游客文案 `访客读者 / 未绑定知乎账号 · 可随时登录同步轨迹`）。游客同样享受不限次数抽卡 [需-10][需-12]。

### 2.2 组件树与组件职责

```
<App>
├─ <QueryProvider> <SessionProvider> <MotionProvider>      // reducedMotion: 系统 + 应用内开关双来源
└─ <AppShell>                                              [稿:app_shell_4_tabs_*]
   ├─ <BrandHeader date={bizDate} title={pageTitle}/>      // Web 顶栏 / Mobile header
   ├─ <PrimaryNav variant="rail|bottom"/>                   // ≥1024px rail(240px)，<1024px fixed bottom
   │    └─ <NavItem icon label href aria-current/>          // 44×44 最小触达 [设计系统]
   └─ <Outlet/>
      ├─ <WelcomePage>                                      [稿:zhihu_oauth_entry_*]
      │   ├─ <CardStackPreview count={3}/>                  // 2 张 card-back + 1 张 hero
      │   ├─ <ZhihuOAuthButton/>  "使用知乎账号登录 / Continue with Zhihu"
      │   ├─ <GuestEntryButton/>  "先看看今日卡 / Preview as guest"
      │   └─ <ConsentLine/>       隐私政策 / 用户协议（文案需统一，见 8.1-⑥）
      ├─ <TodayPage>                                        [稿:today_draw_*]
      │   ├─ <DrawRitualStage>                              // 职责：唯一持有 drawPhase 机
      │   │   ├─ <CardStackLayers remaining/>                 // 装饰层数量 = min(remaining-1, 2)，抽空后不再渲染牌堆
      │   │   ├─ <ExplorationCard3D front={<CardFace/>} back={<CardBack/>}/>
      │   │   ├─ <SkipAnimationButton/>                      // ≥44×44，仅 flipping 阶段可见
      │   │   └─ <ReducedMotionToggle/>
      │   ├─ <DrawnCardsStrip cards onPick/>                 // 【新增】当日已抽卡组：横向可滚缩略卡，点击进 /today/reading/:cardNo
      │   ├─ <DrawCta phase remaining/>                      // "抽今日卡" → "再抽一张（剩 N）" → "今日卡组已抽完"
      │   ├─ <DrawQuotaHint remaining poolSize nextResetAt/> // 【替代原 SingleCardDisciplineHint】"今日已抽 2/5 · 明日 04:00 更新"
      │   └─ <GradeLegend/>                                  // 仅 Web 右列 [稿:web_desktop_demo]
      ├─ <ReadingPage>                                      [稿:topic_content_page_*]
      │   ├─ <ReadingTopBar onCollapse/>                     // "收起" + "来自今日探索卡 · NO. 042"
      │   ├─ <ReadingProgressBar/>                           // 交互稿缺失，建议新增（见 8.2）
      │   ├─ <BlockRenderer blocks>                          // 按 block.type 分发 [假设 A7]
      │   │   ├─ <LeadParagraph/> <Paragraph/> <MechanismCard/>
      │   │   ├─ <InlinePoll/>        // 「卡片内嵌思考 · 选一项直觉」A/B/C
      │   │   ├─ <ConclusionItem grade/>  // 每条结论自带分级徽章
      │   │   └─ <SourcesSection collapsible/>  // "查看溯源 / View sources"
      │   ├─ <ReadingAside/>                                 // ≥1024px：原始分级 / 来源与核查 / 阅读边界
      │   └─ <ReadingFooterActions/>                         // 收藏（aria-pressed）
      ├─ <LibraryPage> → <GradeFilterBar/> <CardArchiveList> <CardArchiveItem/>
      ├─ <TrajectoryPage> → <TrajectoryStats/> <TrajectoryTimeline/>
      └─ <MePage> → <AccountCard/> <MotionPreferenceCard/>
                    <AntiFaveTagPanel/>                      // 二期挂载点，一期不实现 [需-13]
```

> `<DrawnCardsStrip>` 是本次连抽改动引入的唯一新增页面级组件。交互稿没有这个形态（稿内今日页永远只有一张卡），视觉上建议复用卡片库的 `<CardArchiveItem>` 缩略样式 + 横向滚动容器，避免新开一套设计语言（见 8.1-⑯）。

**共享原子组件（对应设计系统 sticker sheet）**

| 组件 | 职责 | 契约要点 |
|---|---|---|
| `<GradeBadge grade size>` | 六级分级徽章 | **强制 icon + 文本 + 色三件套**；色值不得单独表意（设计系统硬约束）。icon 形状固定：实证/共识=实心方、争议=空心方、推测=虚线方、传说=波浪、虚构=斜条 |
| `<ExplorationCard variant>` | 卡面纸质渲染 | `poker-card-paper` / `poker-card-back` 两套 box-shadow + background-image，提到全局 CSS，不内联复制（交互稿 13 个文件各自内联，必须收敛） |
| `<AsyncBoundary query>` | 统一 loading/empty/error | 见 2.5，交互稿完全缺失这三态 |
| `<Button variant size>` | primary/tertiary/icon | 最小 48px 高（交互稿主按钮 `min-h-[48px]`） |

### 2.3 状态管理与数据流

**四层分工**

| 层 | 工具 | 存什么 | 不存什么 |
|---|---|---|---|
| URL | React Router | 当前 tab、正在读的卡号（`/today/reading/:cardNo`）、library 筛选 `?grade=verified` | 动画中间态 |
| 服务端态 | TanStack Query | `today`（含 `drawnCards[]`/`remaining`）、`card:{cardNo}`、`library`、`trajectory`、`me` | 抽卡动画阶段、剩余次数的本地推算 |
| UI 瞬时态 | Zustand `useRitualStore` | `drawPhase`、`skipRequested`、`expandOrigin`（FLIP 矩形）、`justDrawnCardNo` | 任何业务事实 |
| 持久化偏好 | localStorage（`ec.prefs.v1`） | `reducedMotion`、`fontScale` | 登录态、已抽卡组与剩余次数（必须由后端判定） |

**Query key 与失效策略**

```ts
const qk = {
  today:      ['today'] as const,                  // staleTime: 到下一个日切点，gcTime 1h
  card:       (no: string) => ['card', no] as const,// staleTime: Infinity（已发布正文不可变）
  library:    (f: LibraryFilter) => ['library', f] as const, // keepPreviousData, staleTime 5min
  trajectory: ['trajectory'] as const,             // staleTime 1min
  me:         ['me'] as const,
};
// 抽卡成功 → setQueryData(qk.today, res)（服务端返回「整个当日卡组 + remaining」，前端不做增量拼接）
//            + invalidateQueries(qk.library) + invalidateQueries(qk.trajectory)
// 收藏成功 → 乐观更新 card 与 library 的 isCollected，onError 回滚
// 投票成功 → setQueryData(qk.card(no)) 写入 pollResult（含各选项占比）
```

> **连抽下的关键约定**：`POST /today/draw` 的响应是**当日全量快照**（`drawnCards[]` + `remaining` + `poolSize`），不是「刚抽到的那一张」的增量。理由：多端同时抽卡时，增量拼接会让两端的 `drawnCards` 顺序和数量不一致，而全量快照天然收敛。新抽到的卡用响应里的 `justDrawn` 字段标出，供前端决定把哪一张放到卡台中央。

**核心数据流（抽卡，连抽版）**

```
用户点击卡背 / CTA（「抽今日卡」或「再抽一张」）
  → 守卫：phase==='idle' && remaining > 0            // 两个条件都由服务端数据驱动
  → ritual.setPhase('flipping')                      // 立刻起 650ms 动画，不等网络
  → mutateDraw({ idempotencyKey: newUuid() })        // 每次抽卡一个新 key（关键，见下）
  ├─ 成功且动画已结束 → setQueryData(today, res)
  │                     → ritual.justDrawnCardNo = res.justDrawn.cardNo
  │                     → phase='settled'
  ├─ 成功但动画未结束 → 等 onAnimationEnd 再落定（避免闪帧）
  ├─ remaining=0（40904）→ phase='exhausted' + 卡台换「今日卡组已抽完」态
  └─ 其他失败 → phase='error' + 卡背回位 + Toast + 保留重试（见 2.4）
```

> **幂等键语义变了，这是本次改动最容易出事的地方。** v0.1 里「同日第二次抽卡」靠 `uk_draw_per_day` 唯一冲突兜成「幂等等价成功」，所以 key 复用是安全的。现在第二次抽卡是**合法的新业务动作**，必须满足：
> - 同一次点击的网络重试 → **复用同一 key**（防止一次点击扣掉两张卡）；
> - 用户第二次主动点「再抽一张」 → **必须换新 key**（否则会被幂等层回放上一张卡，表现为「点了没反应」）。
>
> 实现上：`key` 由 `useRitualStore` 在进入 `flipping` 时生成并持有，`phase` 回到 `idle`/`settled` 时清空；2.4 的重试拦截器只在同一 mutation 生命周期内复用 key。

### 2.4 接口调用与错误处理

**HTTP 客户端约定**

```ts
// src/api/client.ts
const client = axios.create({
  baseURL: '/api/v1',
  timeout: 8000,
  withCredentials: true,                        // [假设 A5] Cookie 会话
  headers: { 'X-Client': 'web', 'X-Client-Version': __APP_VERSION__ },
});
// 请求拦截：写操作自动注入 Idempotency-Key（uuidv4，存 sessionStorage 以支持重试复用）
// 响应拦截：统一解包 { code, message, data, traceId }
//   code === 0            → return data
//   code === 40101        → 清会话 + navigate('/welcome?from=' + path)
//   code === 40301        → 抛 PermissionError（渲染权限受限态，不跳转）
//   code === 42901        → 抛 RateLimitError（Toast「操作过于频繁」）
//   5xx / 网络错误        → 抛 ServerError（带 traceId，错误态展示「重试」+ 可复制 traceId）
```

**重试矩阵**

| 接口类型 | 重试 | 策略 |
|---|---|---|
| GET 幂等查询 | ✅ 2 次 | 指数退避 300ms / 900ms，仅 5xx 与网络错误 |
| `POST /today/draw` | ✅ 1 次 | **同一次点击的重试必须复用同一 Idempotency-Key**；用户再次主动抽卡必须换新 key（2.3）。禁止把 key 缓存在 sessionStorage 跨点击复用 |
| `POST /cards/:no/collect`、`/poll` | ✅ 1 次 | 同上 |
| 埋点 `POST /events` | ✅ 静默 | `navigator.sendBeacon` 兜底，失败丢弃不打扰用户 |

**错误到 UI 的映射（禁止裸 alert）**

| 场景 | UI 表现 | 可恢复性 |
|---|---|---|
| 今日卡组加载失败 | 卡台位置渲染 `<ErrorState>`：图标 + 「今日卡暂时取不到」+ 「重试」按钮（≥44px） | 可重试 |
| 抽卡失败 | 卡背回位 + 底部 Toast + CTA 变「重试抽卡」；**已抽卡组保持可见可读**（失败不影响已有牌） | 可重试 |
| 抽卡时池已空（40904） | 不报错，卡台切「今日卡组已抽完」+ 下次更新时间；CTA 禁用但不隐藏 | 不可恢复（次日重置） |
| 正文加载失败 | 保留顶栏「收起」可用，正文区 `<ErrorState>` | 可重试 |
| 已登录态失效 | 全屏不跳转，弹 `<SessionExpiredSheet>`「登录已过期」→ 重新授权 / 继续以访客浏览 | 可恢复 |
| 投票失败 | 选项回到未选中，inline 细提示，不阻塞阅读 | 可重试 |
| 收藏失败 | 乐观更新回滚 + Toast | 可重试 |

### 2.5 表单校验与交互状态

本产品几乎无表单（无评论、无创作工具 [需-10]），需校验的输入只有三处：

| 输入 | 规则 | 前端表现 | 后端同规则校验 |
|---|---|---|---|
| 内嵌思考投票 `optionKey` | 枚举 `low|optimal|high`，单选，每卡每人 1 次 | 选中即提交；提交中禁用全部选项（`aria-disabled`）；已投票后选项只读 + 展示结果占比 | ✅ 枚举白名单 + 唯一约束 |
| 「不感兴趣」理由 `reason` | 枚举 `not_interested|too_hard|already_known|disagree_grade|other`；`other` 时 `note` ≤ 200 字 | 单选列表 + 条件文本域；超长实时截断 + 字数计数 | ✅ 枚举 + 长度 + XSS 转义 |
| 卡片库筛选 | `grade` ∈ 六级枚举，`cursor` 为 base64 游标 | 非法值直接从 URL 清掉并回落全量 | ✅ 非法值 → 40001 |

**交互状态的统一实现**

```tsx
// <AsyncBoundary> 统一收口 —— 交互稿里这四态全部缺失，是本次必须补的工程缺口
<AsyncBoundary
  query={todayQuery}
  loading={<TodaySkeleton/>}       // 骨架：卡台矩形 240×330 + 两行文字条，shimmer 用 opacity 而非位移
  empty={<TodayEmptyState/>}       // 「今日卡正在编排中」+ 下次更新时间（bizDate+1 的 04:00）
  error={(e, retry) => <ErrorState error={e} onRetry={retry}/>}
  forbidden={<GuestUpgradeHint/>}  // 权限受限：不跳转，就地引导
/>
```

| 状态 | 触发条件 | 视觉约定 |
|---|---|---|
| 加载（首次） | `isPending && !data` | 骨架屏，保持卡台尺寸占位防跳动（CLS=0） |
| 加载（刷新） | `isFetching && data` | 不遮挡内容，仅顶部 2px 进度条 |
| 提交中 | mutation pending | 按钮内 spinner + `aria-busy` + 禁用，**文案不变**（防宽度抖动） |
| 空态（当日无池） | `poolSize === 0 && drawnCards.length === 0` | 空态插画 + 「今日卡组正在编排中」+ `nextReadyAt` |
| 抽空态（已抽完） | `remaining === 0 && drawnCards.length > 0` | 卡台换为卡组回看视图 + 「今日 5/5 已抽完 · 明日 04:00 更新」；与空态文案必须区分，不要都写「暂无」 |
| 错误 | 4xx/5xx/网络 | 文案 + 重试 + 可复制 traceId（折叠） |
| 禁用 | `remaining===0`、已投票、无网络 | `disabled` + `aria-disabled` + 原因副文案；**不隐藏按钮** |
| 权限受限（游客） | `code=40301` 或 `me.isGuest` | 功能点就地替换为「登录后同步轨迹」软引导，不打断阅读 |
| reduced-motion | 系统 `prefers-reduced-motion` 或应用内开关 | 3D/缩放全部替换为 150ms 透明度交叉淡入（设计系统硬性要求） |

**权限控制（前端侧，只做体验不做安全）**

```ts
const cap = {
  canDraw:        (s, t) => (s.authed || s.guest) && t.remaining > 0,  // 游客同样不限次 [需-10][需-12]
  canCollect:     (s) => s.authed,                     // 游客 → 软引导
  canSyncTraj:    (s) => s.authed,
  canManageTags:  (s) => s.authed,                     // 二期 [需-13]
};
```
> 所有 `cap` 判断仅用于渲染；后端对每个写接口独立鉴权（3.5），前端判断不可信。

### 2.6 关键交互实现细节

#### 2.6.1 抽卡 3D 翻转（650ms）

交互稿参数（三处一致，可直接采用）：`perspective: 1200px`(mobile)/`1400px`(web)、`transition: transform 650ms cubic-bezier(0.22,1,0.36,1)`、keyframes `rotateY(180deg)/translateZ(0)/scale(0.96)` → 45% `rotateY(90deg)/translateZ(24px)(web 28px)/scale(1.03)` → `rotateY(0)/scale(1)`。

```tsx
type DrawPhase = 'idle' | 'flipping' | 'settled' | 'exhausted' | 'error';

function useDrawRitual(today: TodayView) {
  const { phase, setPhase, skipRequested, setJustDrawn } = useRitualStore();
  const reduced = useReducedMotion();                       // 系统 + 应用内开关
  const draw = useMutation({ mutationFn: api.drawToday });

  async function onDraw() {
    if (phase === 'flipping') return;                        // 守卫：防连点（交互稿无此守卫）
    if (today.remaining <= 0) { setPhase('exhausted'); return; }
    const idemKey = crypto.randomUUID();                     // 每次主动抽卡都是新 key [见 2.3]
    setPhase('flipping');
    const animDone = reduced || skipRequested
      ? Promise.resolve()                                    // reduced：150ms 淡入，不做 3D
      : waitAnimationEnd(cardRef.current, 650);
    try {
      const [res] = await Promise.all([draw.mutateAsync({ idemKey }), animDone]);
      applyToday(res);                                       // 全量快照写入 Query 缓存
      setJustDrawn(res.justDrawn.cardNo);                    // 决定卡台中央显示哪一张
      setPhase(res.remaining > 0 ? 'settled' : 'exhausted');
      announce(                                              // aria-live=polite（交互稿缺失）
        `已抽取第 ${res.drawnCards.length} 张：${res.justDrawn.title}，今日还可抽 ${res.remaining} 张`
      );
    } catch (e) {
      setPhase(e.code === 40904 ? 'exhausted' : 'error');     // 池空不是错误
    }
  }
  return { phase, onDraw, canDraw: today.remaining > 0 && phase !== 'flipping' };
}
```

**连抽时卡台的归位动画（交互稿未覆盖，需新增）**：第 2 张之后，卡台中央已经有一张落定卡。实现顺序为
`已落定卡 → 150ms 平移缩小入 <DrawnCardsStrip> 末位 → 牌堆顶卡进入卡台 → 650ms 翻转`。
平移用 FLIP（和 2.6.2 同一套工具函数），总时长 150+650=800ms；`reduced-motion` 下直接替换 DOM + 150ms 淡入。

必须修正的交互稿缺陷：
- **Web 版卡面抽卡后仍不可见**：`#web-card-front` 的 `opacity-0 pointer-events-none` 从未被移除 [稿:web_desktop_demo]。统一按 mobile 的 `backface-visibility: hidden` 实现，禁止用 opacity 控制正反面。
- **「跳过动画」按钮隐藏后无法恢复**，且未抽卡前常驻显示 [稿:mobile_h5_demo]。改为仅 `phase==='flipping'` 可见；reduced-motion 开启时不渲染（无动画可跳）。连抽场景下这条尤其关键：稿里的实现是「点一次就永久隐藏」，第二次抽卡就没有跳过入口了。
- **无 `aria-live` 播报**抽卡结果（13 个文件均无），屏幕阅读器用户无法感知状态变化。

#### 2.6.2 四向展开进入正文（420ms）

交互稿规格：`transform-origin: center center`、`transition: transform 420ms cubic-bezier(0.2,0,0,1), opacity 240ms ease-out`、scale `0.84→1`、radius `16px→0`，分镜节点 0/80/180/300/420ms [稿:4_direction_expansion_storyboard_web]。
**实现方式：FLIP，而不是 scale 整卡**（整卡 scale 会让正文字号在动画期被拉伸，1440 宽屏尤其明显）。

```ts
// 1) 点击卡面或卡组中任一张：记录起点矩形 + 立刻预取正文（避免落地后再 loading）
//    起点元素可能是卡台中央的大卡，也可能是 <DrawnCardsStrip> 里的小卡，FLIP 对两者同构
function onExpand(cardNo: string, el: HTMLElement) {
  const r = el.getBoundingClientRect();
  ritual.setExpandOrigin({ x: r.x, y: r.y, w: r.width, h: r.height });
  qc.prefetchQuery({ queryKey: qk.card(cardNo), queryFn: () => api.getCard(cardNo) });
  navigate(`/today/reading/${cardNo}`);
}

// 2) ReadingPage 挂载：以起点矩形反推 transform，再归零
useLayoutEffect(() => {
  const o = ritual.expandOrigin;
  if (!o || reduced) { el.style.opacity = '1'; return; }      // reduced → 150ms 淡入
  const vw = innerWidth, vh = innerHeight;
  const sx = o.w / vw, sy = o.h / vh;
  el.style.transformOrigin = 'top left';
  el.style.transform = `translate(${o.x}px, ${o.y}px) scale(${sx}, ${sy})`;
  el.style.borderRadius = '16px';
  el.getBoundingClientRect();                                  // 强制 reflow
  el.style.transition = 'transform 420ms cubic-bezier(0.2,0,0,1), border-radius 420ms, opacity 240ms ease-out';
  el.style.transform = 'none';
  el.style.borderRadius = '0';
}, []);
```
- 性能：只动 `transform/opacity/border-radius`，全部可合成；动画期间给容器 `will-change: transform` 并在 `transitionend` 移除。
- 「收起」反向播放同一 FLIP 回到**它展开时的那个元素**（卡台大卡或卡组小卡），`navigate(-1)`，Android 返回键自动复用。
- 若用户直接深链进 `/today/reading/:cardNo`（无 `expandOrigin`），跳过展开动画直接 150ms 淡入。
- 若 `cardNo` 不在当日已抽卡组内（手改 URL 或昨日链接）→ 后端 `40302`，前端重定向到 `/cards/:cardNo`（历史卡阅读）或卡片库，不白屏。

#### 2.6.3 reduced-motion 双来源

```ts
// 交互稿缺陷：web 版缺 @media (prefers-reduced-motion)，mobile 仅有 JS 类；规格文档却要求两者都支持
export function useReducedMotion() {
  const pref = useSyncExternalStore(subscribeMQ, () =>
    matchMedia('(prefers-reduced-motion: reduce)').matches);   // 系统
  const manual = usePrefs(s => s.reducedMotion);               // 应用内开关（持久化）
  return pref || manual;                                       // 或逻辑：任一开启即降级
}
```
CSS 侧必须同时提供两个入口，缺一不可：
```css
/* 单一开关变量，两个入口都只改这个变量，避免规则重复 */
:root            { --ec-motion: 1; }
.reduced-motion  { --ec-motion: 0; }
@media (prefers-reduced-motion: reduce) { :root { --ec-motion: 0; } }

.card-3d {
  transition-duration: calc(650ms * var(--ec-motion));   /* --ec-motion:0 → 0ms，等价于瞬时 */
  /* 降级时 3D 旋转量归零，仅保留 150ms 透明度交叉淡入 */
  transform: rotateY(calc(var(--ec-flip-deg, 0deg) * var(--ec-motion)));
}
.card-3d.is-fade { transition: opacity calc(150ms + 0ms * var(--ec-motion)) ease-out; }
/* 降级路径：KF01 → 150ms opacity crossfade → KF05（分镜稿明示） */
```
> JS 侧 `useReducedMotion()` 的返回值仍必须参与逻辑分支（跳过 `waitAnimationEnd`、不渲染「跳过动画」按钮），CSS 只负责视觉降级。

#### 2.6.4 内嵌思考投票（InlinePoll）

```
点击选项 → 本地标记 selected（150ms 状态色）→ POST /cards/:no/poll
  ├─ 成功：展开「实验结果吻合：4% 是最佳张力区间」结果块（高度动画用 grid-template-rows 0fr→1fr，不用 max-height 猜值）
  ├─ 已投过（code=40902）：静默采用服务端 selectedOption + 结果，不报错
  └─ 失败：取消选中 + inline 提示
```
交互稿里 B 选项是**默认选中**的 [稿:topic_content_page_mobile]，这与「选一项直觉」的语义冲突（会污染投票分布）。**改为默认全不选**，首次进入无选中态（见 8.1-③）。

#### 2.6.5 卡片库筛选与游标分页

交互稿两端条目数与字段不一致（mobile 6 条无摘要 / web 3 条有摘要），且条目不可点击。统一为：
- 字段统一：`cardNo` `bizDate` `grade` `title` `summary`（移动端 `line-clamp-2` 隐藏摘要而不是不下发）。
- 条目可点 → `/cards/:cardNo`。
- 筛选 = URL query，六级 chip 多选；游标分页 `cursor`，移动端 `IntersectionObserver` 触底加载。
- 连抽后卡片库增长速率变为约 \(5\) 张/天 [假设 A8]，游标分页与 `gradeFacets` 从一期就必须到位，不能先用全量返回凑合。

#### 2.6.6 连抽的卡组管理（本次改动新增）

```
TodayPage 的三种稳定形态（由服务端 today 数据唯一决定）：
  A. drawnCards=[] && poolSize>0      → 牌堆 + 「抽今日卡 / Draw today's card」
  B. 0 < drawnCards.length < poolSize → 卡台中央 justDrawn 卡 + 卡组条 + 「再抽一张（剩 N）」
  C. drawnCards.length === poolSize   → 卡组回看视图 + 禁用 CTA + 「今日 N/N 已抽完」
```
- **卡台中央显示哪一张**：优先 `ritual.justDrawnCardNo`；页面刷新后该值丢失，退化为 `drawnCards` 的最后一张（`drawn_at` 最大）。这是刻意的降级，不把它持久化到 localStorage——它属于动画上下文而非业务事实。
- **卡组条排序**：严格按 `drawn_at` 升序（抽到的先后顺序），不按 `cardNo`，让用户的「牌」有时间叙事。
- **卡组条不做虚拟滚动**：池容量 5 张 [假设 A8]，常规数量下虚拟滚动是过度设计；若后续池容量上到 20+ 再加。
- **已读标记**：卡组条每张卡角标显示 `maxPct>=80` 的已读态，让用户知道哪张还没读完（口径同 [需-14]）。

### 2.7 性能、兼容性、埋点与验收标准

**性能预算（移动 4G，中端安卓）**

| 指标 | 目标 | 手段 |
|---|---|---|
| FCP | < 1.2s | 构建期 Tailwind（删 CDN 运行时）、路由级 code-split、关键 CSS 内联 |
| LCP（今日卡） | < 2.0s | `/today` 接口与首屏 HTML 并行；卡面文字为纯文本非图片 |
| CLS | < 0.05 | 骨架屏锁定卡台尺寸；字体 `size-adjust` + `font-display: swap` |
| INP | < 200ms | 抽卡乐观起播；动画只用 transform/opacity |
| 翻卡/展开帧率 | ≥ 55fps | 合成层动画 + `will-change` 即用即弃；禁用 `backdrop-filter`（设计系统也禁止） |
| 中文字体 | 首屏 < 150KB | Noto Sans SC 按 `unicode-range` 分片（常用 3500 字优先）+ 本地 PingFang SC 优先 `local()` |
| JS 首包 | < 180KB gzip | 不引入动效库；dayjs 替代 moment |

**兼容性**（Q5 已确认 A 档）：iOS Safari ≥ 15、Android Chrome ≥ 100、桌面 Chrome/Edge/Safari 最近两版。
- `@container` 容器查询在 iOS 15 不支持 → 用断点作 fallback（`@supports (container-type: inline-size)` 渐进增强）。
- 3D transform 在低端机降级：`matchMedia('(update: slow)')` 或 `deviceMemory < 4` 时自动走 reduced 路径。
- 1440 Web 与 375 H5 之外的中间态（768/1024 平板）交互稿未给稿 → 规则：`<1024` 用移动布局（bottom nav），`≥1024` 用 rail，阅读页正文列最大 720px、aside 280px（取自 Web 稿 `grid-cols-[720px_280px]`）。

**埋点方案**

| 事件 | 时机 | 关键参数 |
|---|---|---|
| `page_view` | 路由变化 | `path, referrer, bizDate, isGuest` |
| `auth_entry_click` | 登录/游客按钮 | `mode: zhihu|guest` |
| `card_draw_start` / `card_draw_success` / `card_draw_fail` | 抽卡 | `cardNo, grade, latencyMs, skipped, reduced, errCode,` **`drawSeq`（当日第几次抽）、`remainingAfter`** |
| `pool_exhausted` | 当日抽空 | `poolSize, elapsedMinSinceFirstDraw` —— 连抽的核心观测指标：池容量是否够用 [假设 A8] |
| `card_expand` | 进正文 | `cardNo, fromDepth,` **`entry: stage|strip`（从卡台还是卡组条进入）** |
| `reading_progress` | 25/50/75/100% 节流上报 | `cardNo, pct, dwellMs` |
| `poll_vote` | 投票成功 | `cardNo, option` |
| `source_expand` | 展开溯源 | `cardNo, sourceCount` |
| `card_collect` | 收藏/取消 | `cardNo, action` |
| `feedback_negative` | 「不感兴趣」提交 | `cardNo, reason, tags[]` → 一期只落库留存，anti-fave 消费留到二期 [需-13] |
| `motion_pref_change` | 开关减弱动态 | `enabled, source: system|manual` |
| `skip_animation` | 点跳过 | `phase` |

实现：`useAnalytics()` 批量队列，≤10 条或 ≥5s 或 `visibilitychange=hidden` 时 flush（`sendBeacon`），携带 `sessionId + traceId`。

**前端验收标准（可测）**

1. 同一账号同日重复进入 `/today`，已抽卡组数量、顺序、`remaining` 与刷新前一致，**刷新后不回到未抽卡**（修复 demo 无持久化缺陷）。
2. 连抽 N 次（N = 池容量）后 CTA 变为禁用的「今日 N/N 已抽完」，再次点击不发请求；次日 04:00 后重新可抽。
3. 同一次点击因网络超时自动重试，最终只消耗一张卡（幂等键复用生效）；手动点「再抽一张」必定抽到新卡（幂等键更新生效）。
4. 双端同时各抽一次，两端刷新后 `drawnCards` 完全一致且无重复卡号。
5. 开启系统「减弱动态」后，翻卡、卡台归位与四向展开均无 3D/缩放，仅 150ms 淡入，且「跳过动画」按钮不渲染。
6. 断网下进入 `/today` 显示错误态 + 重试；抽卡失败时已抽卡组仍可点开阅读。
7. 键盘 Tab 可完成：登录 → 抽卡（Enter/Space）→ 再抽一张 → 从卡组条进入任一张 → 投票 → 收起；焦点不丢、overlay 内焦点锁定。
8. Lighthouse 移动端 Performance ≥ 85、Accessibility ≥ 95。
9. 375/768/1024/1440 四个宽度无横向滚动、无元素重叠、触达目标均 ≥44×44；卡组条在 375px 下满池时可横向滚动且不挤压卡台。
10. 所有分级徽章在灰度截图下仍可区分（icon 形状差异验证）。

---

## 3. 后端技术方案

### 3.1 模块划分与分层设计

```
cmd/
  api/main.go              # Gin HTTP 服务（无状态）
  curator/main.go          # 离线内容生产流水线（cron / 手动触发）[需-7][需-9]
  migrate/main.go          # golang-migrate 包装
internal/
  transport/http/
    router.go              # 路由注册、中间件装配
    handler/               # 入参绑定 + 校验 + 错误码映射，零业务逻辑
      today.go card.go library.go trajectory.go me.go auth.go event.go
    middleware/
      session.go           # Cookie → session（Redis）→ ctx.user
      idempotency.go       # Idempotency-Key 幂等拦截
      ratelimit.go         # 令牌桶（Redis），按 user/ip/route 维度
      recover.go trace.go access_log.go cors.go
  service/
    today/                 # 当日候选池读取、连抽发牌、抽卡状态机 [需-10]
    card/                  # 正文读取、投票、收藏、反馈
    auth/                  # 知乎 OAuth、游客会话、轨迹合并
    trajectory/            # 轨迹统计
    antifave/              # 【二期】破茧引擎打分；一期只保留 Scorer 接口 + NoopScorer [需-13]
    event/                 # 埋点写入（异步批量）
  repo/
    postgres/              # sqlc 生成的 query + 手写事务封装
    redis/                 # 缓存、幂等键、限流、singleflight
  domain/                  # 实体、枚举、状态机、领域错误（不依赖框架）
  pkg/                     # errcode, logger(zap), metrics(prom), clock, idgen
  external/
    zhihu/                 # 官方鉴权客户端 + 配额守卫 + 断路器（仅 curator 调用）[需-7]
    llm/                   # 槽位填充客户端（仅 curator 调用）[需-9]
```

**分层铁律**
1. `handler` 不碰 SQL、`service` 不碰 `*gin.Context`、`repo` 不含业务判断。
2. **`external/zhihu` 与 `external/llm` 禁止被 `transport` 或 `service` 引用**（编译期靠 lint 规则 `depguard` 卡住）。线上请求链路零外部依赖，是 P99 < 500ms [需-3] 与配额约束 [需-7] 的结构保障。
3. 领域错误用 `domain.Err*` 哨兵，`handler` 单点映射为错误码（4.4）。

### 3.2 数据模型与表结构

**实体关系**

```
users 1─n user_sessions
users 1─n user_card_draws n─1 cards
users 1─n user_card_collections n─1 cards
users 1─n user_card_polls n─1 cards
users 1─n user_feedbacks n─1 cards
users 1─n user_tag_prefs n─1 tags          -- anti-fave 正/负向标签 [需-5][需-6]
cards 1─n card_blocks                       -- 结构化正文 [假设 A7]
cards 1─n card_sources                      -- 溯源文献
cards n─n tags  (card_tags)
daily_pool     1─n cards                    -- 每日候选池（biz_date, seq）[需-10][需-11]
almanac_days 1─1 biz_date                   -- 二十四节气 + 黄历 [需-5]
```

#### DDL 草案（PostgreSQL 15）

```sql
-- ========== 枚举 ==========
CREATE TYPE epistemic_grade AS ENUM
  ('verified','consensus','contested','speculative','legend','fiction');  -- 实证/共识/争议/推测/传说/虚构
CREATE TYPE card_status AS ENUM ('draft','pending_review','approved','scheduled','published','archived','withdrawn');
CREATE TYPE block_type  AS ENUM ('lead','paragraph','mechanism_card','conclusion','inline_poll','quote','source_ref');
CREATE TYPE tag_polarity AS ENUM ('positive','negative');
CREATE TYPE feedback_reason AS ENUM ('not_interested','too_hard','already_known','disagree_grade','other');

-- ========== 用户 ==========
CREATE TABLE users (
  id            BIGSERIAL PRIMARY KEY,
  is_guest      BOOLEAN     NOT NULL DEFAULT TRUE,              -- [需-12] 游客留痕
  device_id     TEXT,                                           -- 游客标识
  zhihu_open_id TEXT,                                            -- 知乎 OAuth 唯一 id
  nickname      TEXT        NOT NULL DEFAULT '访客读者',
  avatar_url    TEXT,
  merged_into   BIGINT      REFERENCES users(id),                -- 游客→正式账号合并后指向
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_users_zhihu   ON users(zhihu_open_id) WHERE zhihu_open_id IS NOT NULL;
CREATE UNIQUE INDEX uk_users_device  ON users(device_id)     WHERE device_id IS NOT NULL AND is_guest;

-- ========== 卡片 ==========
CREATE TABLE cards (
  id            BIGSERIAL PRIMARY KEY,
  card_no       INTEGER     NOT NULL,                            -- 展示用 NO. 042
  status        card_status NOT NULL DEFAULT 'draft',
  grade         epistemic_grade NOT NULL,
  discipline    TEXT        NOT NULL,                            -- '认知科学'
  sub_topic     TEXT,                                            -- '注意力机制'
  title         TEXT        NOT NULL CHECK (char_length(title) BETWEEN 8 AND 60),
  summary       TEXT        NOT NULL CHECK (char_length(summary) <= 120),
  lead_text     TEXT        NOT NULL,
  reading_minutes SMALLINT  NOT NULL CHECK (reading_minutes BETWEEN 1 AND 30),
  verifier      TEXT        NOT NULL DEFAULT '知乎专业编辑部',    -- 核查方
  verified_at   DATE        NOT NULL,                            -- 核查日期
  grade_rationale TEXT,                                          -- Web aside「卡片原始分级」说明
  source_count  SMALLINT    NOT NULL DEFAULT 0,
  reviewer_id   BIGINT,                                          -- 人工审核人 [需-9]
  published_at  TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_cards_card_no ON cards(card_no);
CREATE INDEX idx_cards_status_grade  ON cards(status, grade);
CREATE INDEX idx_cards_published     ON cards(published_at DESC) WHERE status = 'published';

CREATE TABLE card_blocks (
  id         BIGSERIAL PRIMARY KEY,
  card_id    BIGINT     NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  seq        SMALLINT   NOT NULL,
  type       block_type NOT NULL,
  grade      epistemic_grade,                                    -- conclusion 类型单独分级
  payload    JSONB      NOT NULL,                                -- {text} / {question,options[]} / {title,body}
  CONSTRAINT uk_card_blocks_seq UNIQUE (card_id, seq)
);
CREATE INDEX idx_card_blocks_card ON card_blocks(card_id, seq);

CREATE TABLE card_sources (
  id        BIGSERIAL PRIMARY KEY,
  card_id   BIGINT   NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  seq       SMALLINT NOT NULL,
  citation  TEXT     NOT NULL,     -- 'Dietrich, A. (2004). ... Consciousness and Cognition, 13(4), 746–761.'
  url       TEXT,
  peer_reviewed BOOLEAN NOT NULL DEFAULT TRUE,
  zhihu_question_id TEXT,          -- 关联知乎问题（若有）[需-8]
  CONSTRAINT uk_card_sources_seq UNIQUE (card_id, seq)
);

-- ========== 标签与 anti-fave ==========
CREATE TABLE tags (
  id            BIGSERIAL PRIMARY KEY,
  external_name TEXT NOT NULL,     -- 直接沿用外部平台分类，不自建 [需-6]
  external_id   TEXT,
  normalized    TEXT NOT NULL,     -- lower(trim)，用于去重匹配
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_tags_normalized ON tags(normalized);

CREATE TABLE card_tags (
  card_id BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  tag_id  BIGINT NOT NULL REFERENCES tags(id),
  weight  SMALLINT NOT NULL DEFAULT 100,
  PRIMARY KEY (card_id, tag_id)
);
CREATE INDEX idx_card_tags_tag ON card_tags(tag_id);

CREATE TABLE user_tag_prefs (
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  tag_id     BIGINT NOT NULL REFERENCES tags(id),
  polarity   tag_polarity NOT NULL,
  source     TEXT NOT NULL,        -- 'feedback' | 'manual' | 'derived'
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, tag_id)
);
CREATE INDEX idx_user_tag_prefs_neg ON user_tag_prefs(user_id) WHERE polarity = 'negative';

-- ========== 排期与黄历环境变量 ==========
CREATE TABLE almanac_days (                                      -- [需-5] 只有节气与黄历，无天气
  biz_date      DATE PRIMARY KEY,
  solar_term    TEXT,              -- '大雪'
  lunar_date    TEXT NOT NULL,     -- '乙巳年十月十五'
  almanac_yi    TEXT[],            -- 宜
  almanac_ji    TEXT[],            -- 忌
  keyword_hints TEXT[] NOT NULL DEFAULT '{}'                      -- 环境变量 → 查询词映射 [需-8]
);

-- 【v0.2 变更】daily_schedule（每日一张）→ daily_pool（每日候选池，可连抽）[需-10][需-11]
CREATE TABLE daily_pool (
  biz_date   DATE     NOT NULL,
  seq        SMALLINT NOT NULL CHECK (seq >= 1),                 -- 发牌顺序，固定不随机 [假设 A9]
  card_id    BIGINT   NOT NULL REFERENCES cards(id),
  score      NUMERIC(6,3),         -- 【二期】anti-fave 打分留痕，一期为 NULL [需-13]
  score_meta JSONB,                -- 【二期】{freshness, diversity, term_match, neg_hit}
  locked_by  BIGINT,               -- 人工编排人（一期必填，体现「人工编选」口径 [需-9]）
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (biz_date, seq)
);
CREATE UNIQUE INDEX uk_daily_pool_card_per_day ON daily_pool(biz_date, card_id);  -- 同日同卡不重复入池
CREATE UNIQUE INDEX uk_daily_pool_card ON daily_pool(card_id);        -- 一张卡全局只编排一次
CREATE INDEX idx_daily_pool_date_seq ON daily_pool(biz_date, seq);    -- 发牌查询：取最小未抽 seq

-- ========== 用户行为（抽卡 / 收藏 / 投票 / 反馈）==========
CREATE TABLE user_card_draws (
  id         BIGSERIAL PRIMARY KEY,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  biz_date   DATE   NOT NULL,
  card_id    BIGINT NOT NULL REFERENCES cards(id),
  pool_seq   SMALLINT NOT NULL,                                   -- 冗余 daily_pool.seq，便于按发牌序回放
  drawn_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  client     TEXT,
  -- 【v0.2 变更】删除 uk_draw_per_day (user_id, biz_date)：每日不再限一张 [需-10]
  -- 新约束的作用：防止同一张卡被同一用户抽到两次（连抽去重的数据库级保障）
  CONSTRAINT uk_draw_user_card UNIQUE (user_id, card_id)
);
CREATE INDEX idx_draws_user_time ON user_card_draws(user_id, biz_date DESC, drawn_at DESC);
CREATE INDEX idx_draws_user_date ON user_card_draws(user_id, biz_date);   -- 当日已抽集合 / 计数

CREATE TABLE user_card_collections (
  user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id      BIGINT NOT NULL REFERENCES cards(id),
  collected_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, card_id)
);
CREATE INDEX idx_collections_user_time ON user_card_collections(user_id, collected_at DESC);

CREATE TABLE user_card_polls (
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id    BIGINT NOT NULL REFERENCES cards(id),
  block_id   BIGINT NOT NULL REFERENCES card_blocks(id),
  option_key TEXT   NOT NULL,       -- 'low' | 'optimal' | 'high'
  voted_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, block_id)   -- 每人每题一次
);
CREATE INDEX idx_polls_block_option ON user_card_polls(block_id, option_key);

CREATE TABLE poll_option_counters (                                -- 结果占比读路径，避免 count(*) 扫表
  block_id   BIGINT NOT NULL REFERENCES card_blocks(id) ON DELETE CASCADE,
  option_key TEXT   NOT NULL,
  votes      BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (block_id, option_key)
);

CREATE TABLE user_feedbacks (
  id         BIGSERIAL PRIMARY KEY,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id    BIGINT NOT NULL REFERENCES cards(id),
  reason     feedback_reason NOT NULL,                            -- 「不感兴趣」理由选项 [需-6]
  note       TEXT CHECK (note IS NULL OR char_length(note) <= 200),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT uk_feedback_once UNIQUE (user_id, card_id)
);

CREATE TABLE reading_progress (
  user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id      BIGINT NOT NULL REFERENCES cards(id),
  max_pct      SMALLINT NOT NULL DEFAULT 0 CHECK (max_pct BETWEEN 0 AND 100),
  dwell_ms     INTEGER  NOT NULL DEFAULT 0,
  completed_at TIMESTAMPTZ,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, card_id)
);

-- ========== 会话、幂等、事件 ==========
CREATE TABLE user_sessions (          -- Redis 为主，PG 做审计与强制下线
  id          TEXT PRIMARY KEY,       -- opaque，32B 随机
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  user_agent  TEXT, ip INET,
  expires_at  TIMESTAMPTZ NOT NULL,
  revoked_at  TIMESTAMPTZ,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sessions_user ON user_sessions(user_id) WHERE revoked_at IS NULL;

CREATE TABLE idempotency_records (
  key          TEXT PRIMARY KEY,      -- {user_id}:{route}:{client_key}
  request_hash TEXT NOT NULL,
  status_code  SMALLINT NOT NULL,
  response     JSONB    NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_idem_created ON idempotency_records(created_at);   -- 定时清理 >24h

CREATE TABLE analytics_events (        -- 按月分区
  id         BIGSERIAL,
  user_id    BIGINT,
  event      TEXT NOT NULL,
  card_id    BIGINT,
  props      JSONB NOT NULL DEFAULT '{}',
  trace_id   TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
) PARTITION BY RANGE (created_at);
CREATE INDEX idx_events_event_time ON analytics_events(event, created_at DESC);
```

**索引说明（为什么是这些）**

| 索引 | 服务的查询 | 必要性 |
|---|---|---|
| `uk_draw_user_card (user_id, card_id)` | 抽卡写入 | **连抽去重的最终防线**：并发抽卡时保证同一张卡不会被同一用户抽到两次，由唯一冲突驱动重试下一张（3.4） |
| `idx_draws_user_date (user_id, biz_date)` | 当日已抽集合、`remaining` 计算 | 发牌路径的核心索引：`WHERE user_id=? AND biz_date=?` |
| `idx_draws_user_time` | 轨迹列表、库中「已抽」标记 | 覆盖 `WHERE user_id=? ORDER BY biz_date DESC, drawn_at DESC LIMIT n` |
| `idx_cards_published (published_at DESC) WHERE status='published'` | 卡片库游标分页 | 部分索引，避免扫 draft/pending |
| `idx_cards_status_grade` | 库按分级筛选、curator 候选池 | 复合前缀匹配 |
| `idx_user_tag_prefs_neg` 部分索引 | 【二期】anti-fave 负向硬过滤 | 一期建表不建逻辑，索引一并建好避免后续加索引锁表 |
| `idx_daily_pool_date_seq` | 发牌：取当日最小未抽 `seq` | 连抽主路径查询 |
| `uk_daily_pool_card` | 编排查重 | 防同一张卡被编排进多天 |
| `idx_polls_block_option` | 兜底重算计数器 | 日常读走 `poll_option_counters` |

### 3.3 核心业务逻辑与状态机

#### 3.3.1 今日卡状态机（用户维度，服务端唯一判定）

**【v0.2 重写】连抽模型下，状态不再是「抽了/没抽」的二值，而是由 `(poolSize, drawnCount)` 两个计数共同决定。**

```
                    ┌──────────────┐  当日 daily_pool 无记录 / 池内卡均非 published
                    │ NOT_READY    │◄──────────────────────────────────┐
                    └──────┬───────┘                                   │
          poolSize > 0     │                                           │ 日切 04:00
                           ▼                                           │ (drawnCount 归零)
                    ┌──────────────┐                                   │
                    │ FRESH        │  drawnCount = 0                   │
                    │ (牌堆待抽)   │                                   │
                    └──────┬───────┘                                   │
         POST /today/draw  │                                           │
                           ▼                                           │
                    ┌──────────────┐  POST /today/draw （可重复）        │
              ┌────►│ PARTIAL      │──────────┐                        │
              │     │ 0<drawn<pool │◄─────────┘                        │
              │     └──────┬───────┘                                   │
              └────────────┘      │ drawnCount = poolSize              │
                 remaining>0      ▼                                    │
                            ┌──────────────┐                           │
                            │ EXHAUSTED    │───────────────────────────┘
                            │ (今日抽完)   │   跨日重置，不补抽 [需-10]
                            └──────────────┘
```

| 状态 | `drawState` | 接口返回 | 前端表现 |
|---|---|---|---|
| NOT_READY | `not_ready` | `poolSize:0, drawnCards:[], nextReadyAt` | 空态「今日卡组正在编排中」 |
| FRESH | `fresh` | `poolSize:5, remaining:5, drawnCards:[], cardBack` | 牌堆 + 「抽今日卡 / Draw today's card」 |
| PARTIAL | `partial` | `drawnCards:[...], remaining:N>0, justDrawn` | 卡台中央卡 + 卡组条 + 「再抽一张（剩 N）」 |
| EXHAUSTED | `exhausted` | `drawnCards:[...满池], remaining:0, nextResetAt` | 卡组回看 + 禁用 CTA + 「今日 5/5 已抽完」 |

**关键规则（连抽下依然成立，且更重要）**
1. **未抽到的卡绝不下发任何内容字段。** `cardBack` 只含 `cardNo` 与 `bizDate`（交互稿卡背确实只显示这两项 [稿:today_draw_mobile]）。连抽场景下这点容易被破坏：实现时不要为了「卡组条预留占位」而把池内未抽卡的标题一起返回，那等于把整池内容提前泄露给抓包。
2. **`remaining` 必须服务端算。** `remaining = poolSize - drawnCount`，其中 `drawnCount` 来自 `user_card_draws` 的当日计数，不信任客户端。
3. **发牌顺序确定性。** 取 `daily_pool` 中 `seq` 最小且该用户未抽过的一张 [假设 A9]，使同日所有用户的第 N 张一致，便于客服复现与内容编排预期。

#### 3.3.2 卡片生命周期状态机（内容侧）

```
draft ──提交──► pending_review ──人工通过──► approved ──入池──► scheduled ──日切──► published
                                                   (写入 daily_pool(biz_date,seq))
  ▲                   │ 驳回                                                         │
  └───────────────────┘                                                    撤稿 ▼     │ 次日
                                                                      withdrawn   archived
```
- `published` → `withdrawn` 为**唯一的线上热修路径**。连抽模型下撤稿的影响被局部化：撤一张卡只是让当日 `poolSize` 减 1（该 `seq` 跳过），不再像 v0.1 那样直接导致当日开天窗；只有整池不可用才回到 `not_ready`（见 3.6 兜底池）。
- 已抽到被撤稿卡的用户：抽卡记录与阅读进度保留（历史事实不回滚），卡组条该张标记「已下架」，正文仍可读（已缓存版本）。
- 状态转移集中在 `service/card/transition.go`，用显式转移表而非 if 链：
```go
var allowed = map[Status][]Status{
  Draft:        {PendingReview},
  PendingReview:{Approved, Draft},
  Approved:     {Scheduled, Draft},   // Scheduled = 已写入 daily_pool
  Scheduled:    {Published, Approved},// 回退到 Approved 需同时删除 daily_pool 行（同一事务）
  Published:    {Withdrawn, Archived},
  Withdrawn:    {PendingReview},
}
func (s *Svc) Transition(ctx, id int64, to Status, actor int64) error {
  // SELECT ... FOR UPDATE → 校验 allowed[from] 含 to → UPDATE + 写 audit_log
}
```

#### 3.3.3 连抽发牌逻辑（一期核心）+ anti-fave 降级为二期挂载点 [需-13]

**一期：人工编排 + 确定性发牌，零打分逻辑。**

```go
// 一期只保留接口，不实现打分；避免二期接入时改调用方 [需-13]
type Scorer interface {
    Pick(ctx context.Context, candidates []Card, c PickCtx) (Card, Meta, error)
}
type NoopScorer struct{} // 一期：按人工编排的 daily_pool.seq 顺序返回，不参与选择
```

**发牌算法（service/today/deal.go）**

```go
// 取「当日池内 seq 最小、且该用户未抽过」的一张
const dealSQL = `
  SELECT p.seq, p.card_id
    FROM daily_pool p
    JOIN cards c ON c.id = p.card_id AND c.status = 'published'
   WHERE p.biz_date = $1
     AND NOT EXISTS (
           SELECT 1 FROM user_card_draws d
            WHERE d.user_id = $2 AND d.card_id = p.card_id)
   ORDER BY p.seq
   LIMIT 1`
```
- 该查询走 `idx_daily_pool_date_seq` + `uk_draw_user_card`，池容量个位数时稳定在 1ms 内。
- 池内卡 `status != 'published'`（被撤稿）自动跳过，无需额外补偿逻辑——这是把撤稿影响局部化的关键。
- `NOT EXISTS` 用 `(user_id, card_id)` 唯一索引回表，比 `NOT IN (子查询)` 更稳（后者在 NULL 存在时语义有坑）。

**二期接入点（不在本期实现）**：把 `ORDER BY p.seq` 换成 `ORDER BY antifave_score DESC`，并在 `PickCtx` 里注入用户负向标签集做硬过滤。届时需要的字段（`daily_pool.score`、`score_meta`、`user_tag_prefs`）本期已建好，**二期不需要改表结构**，只加索引与逻辑。这是本期刻意付出的少量冗余成本，换取二期零迁移。

#### 3.3.4 游客 → 登录 轨迹合并 [需-12]

```go
func (s *AuthSvc) MergeGuest(ctx context.Context, guestID, realID int64) error {
  return s.tx(ctx, func(q *Queries) error {
    // 1) 抽卡记录：按 (user_id, card_id) 取并集；两边抽过同一张卡 → 保留较早的 drawn_at
    //    【v0.2】连抽后合并不再是「同一天二选一」，而是卡级并集；
    //    若并集后当日数量超过该日 poolSize（理论不可能，除非池被改过），以实际记录为准不截断
    q.MergeDraws(ctx, guestID, realID)   // INSERT ... ON CONFLICT (user_id, card_id) DO NOTHING
    // 2) 收藏、阅读进度：取并集，进度取 max_pct 较大者
    q.MergeCollections(ctx, guestID, realID)
    q.MergeProgress(ctx, guestID, realID)
    // 3) 投票：每题一次，冲突保留正式账号；计数器不重算（游客票已计入，避免双计需在此扣减）
    q.MergePolls(ctx, guestID, realID)
    // 4) 标签偏好：负向优先（任一侧为 negative 则结果为 negative）—— 二期才消费，但一期就要正确合并
    q.MergeTagPrefs(ctx, guestID, realID)
    // 5) 标记游客账号已合并，禁止再登录
    return q.MarkMerged(ctx, guestID, realID)
  })
}
```
合并是**一次性、不可逆**操作，必须整事务；失败不得部分生效。接口 `POST /auth/claim-guest` 带 `Idempotency-Key`。

### 3.4 事务、幂等、并发与一致性

**事务边界（谁必须在一个事务里）**

| 操作 | 事务内容 | 隔离级别 |
|---|---|---|
| 抽卡（连抽） | `SELECT 下一张未抽卡` + `INSERT user_card_draws`（冲突则重试下一张） | Read Committed + 唯一约束 + 有界重试 |
| 投票 | `INSERT user_card_polls` + `UPSERT poll_option_counters(votes+1)` | Read Committed |
| 游客合并 | 5 张表（3.3.4） | **Repeatable Read**（防中途新增记录漏迁） |
| 卡片状态流转 | `SELECT FOR UPDATE cards` + `UPDATE` + `INSERT audit_log` | Read Committed |
| 编排入池 | `INSERT daily_pool` + `UPDATE cards.status='scheduled'` | Read Committed |

**抽卡幂等 + 并发（最关键路径，v0.2 完全重写）**

> ⚠️ **v0.1 的幂等前提已失效。** 原方案靠 `uk_draw_per_day` 把「同日第二次抽卡」变成唯一冲突，再当作幂等成功返回。现在第二次抽卡是合法动作，这条路径没了，**幂等只能由 `Idempotency-Key` 单独承担**。如果照抄 v0.1 代码，会出现「网络重试一次扣两张卡」的资损级 bug（对本产品而言，内容配额就是资源）。

```go
func (s *TodaySvc) Draw(ctx context.Context, uid int64, idemKey string) (*TodayView, error) {
    bizDate := s.clock.BizDate()                        // [假设 A2] 04:00 日切

    // ① 幂等：唯一防重入口。中间件已用 SETNX idem:{key} 拦截并回放，
    //    此处不再做"同日已抽即成功"的兜底——那会把合法的第二次抽卡误判为重复。
    // ② 读当日池（Redis 命中率 ~100%）
    pool, err := s.cache.DailyPool(ctx, bizDate)        // []{seq, cardID}
    if err != nil || len(pool) == 0 { return nil, domain.ErrTodayNotReady }

    // ③ 读该用户当日已抽集合（Redis SET，miss 回 DB）
    drawn, err := s.cache.UserDrawnCards(ctx, uid, bizDate)
    if err != nil { return nil, err }
    if len(drawn) >= len(pool) { return nil, domain.ErrPoolExhausted }   // → 40904

    // ④ 发牌 + 并发安全：不加锁，靠 uk_draw_user_card。
    //    多端同时抽时两个请求可能选到同一张 seq，冲突者跳到下一张，最多重试 len(pool) 次。
    for attempt := 0; attempt < len(pool); attempt++ {
        next, ok := s.deal(pool, drawn)                 // seq 最小且未抽 [假设 A9]
        if !ok { return nil, domain.ErrPoolExhausted }

        err = s.repo.InsertDraw(ctx, uid, bizDate, next.CardID, next.Seq)
        if err == nil {
            s.cache.AddUserDrawnCard(ctx, uid, bizDate, next.CardID)
            s.events.AsyncPush(ctx, Event{Name: "card_drawn", UID: uid,
                CardID: next.CardID, Props: map[string]any{"drawSeq": len(drawn) + 1}})
            return s.View(ctx, uid, bizDate, next.CardID) // 全量快照 + justDrawn
        }
        if !isUniqueViolation(err) { return nil, err }
        drawn = append(drawn, next.CardID)              // 被别的请求抢走了，试下一张
    }
    return nil, domain.ErrPoolExhausted
}
```

**设计取舍**

| 选择 | 理由 | 被否方案 |
|---|---|---|
| 唯一约束 + 有界重试，不加分布式锁 | 冲突只在「同一用户多端同时点」这个极低频场景发生，重试上限 = 池容量（5 次），最坏成本仍远低于每次抽卡都付锁的 RTT | Redis 分布式锁：给 100% 请求加成本，去换 0.1% 场景的正确性 |
| 幂等键由前端按「每次点击」生成 | 服务端无法区分「重试」与「再抽一张」——这个语义只有发起点击的客户端知道 | 服务端按时间窗去重：会把快速连点两次的合法连抽误判为重复 |
| `remaining` 不缓存，每次由 `poolSize - |drawn|` 现算 | 两个来源都已在 Redis，现算零额外 IO，且避免「缓存的 remaining 与实际抽卡记录不一致」这类最难查的 bug | 单独缓存 `remaining` 计数器：需要和 draws 表做一致性维护 |

**P99 影响**：抽卡路径 = 2 次 Redis 读（池 + 已抽集合）+ 1 次 INSERT + 1 次 SELECT（全量快照）≈ 4~10ms，仍远低于 500ms 预算 [需-3]。

**幂等中间件实现**

```
POST 且带 Idempotency-Key：
  key = sha256(uid + route + clientKey)
  SETNX idem:{key} = "processing" EX 60
  ├─ 成功 → 执行业务 → 将 {status, body} 写入 Redis(EX 24h) 与 idempotency_records → 返回
  ├─ 已存在且值为 processing → 409 ERR_IN_PROGRESS（前端退避 300ms 重试一次）
  └─ 已存在且有结果 → 校验 request_hash 一致 → 直接回放；不一致 → 422 ERR_IDEMPOTENCY_CONFLICT
```

**一致性策略**

| 数据 | 一致性级别 | 说明 |
|---|---|---|
| 抽卡事实与已抽集合 | 强一致 | DB 唯一约束为准，写后立即读主库；Redis 已抽集合仅为加速，miss 回 DB 重建 |
| 当日候选池 | 最终一致（≤5s） | Redis 缓存，编排/撤稿变更主动 DEL + 版本号 `pool:v{n}` |
| `remaining` | 强一致（现算） | 不独立缓存，由 `poolSize - |drawn|` 实时计算（3.4 取舍表） |
| 投票占比 | 最终一致 | 计数器异步校准任务每小时按 `user_card_polls` 重算一次 |
| 轨迹统计 | 最终一致（≤60s） | Redis 缓存 60s，不要求实时 |
| 阅读进度 | 最终一致 | 客户端节流上报，服务端 `GREATEST(max_pct, new)` 单调不回退 |

### 3.5 权限、校验、日志、监控与异常处理

**鉴权与权限矩阵**

```
中间件链：recover → trace → access_log → cors → ratelimit → session → idempotency → handler
```

| 接口 | 游客 | 已登录 | 运营后台 |
|---|---|---|---|
| `GET /today`、`GET /cards/:no` | ✅ | ✅ | ✅ |
| `POST /today/draw` | ✅ 不限次数 [需-10][需-12] | ✅ 不限次数 | — |
| `POST /cards/:no/poll` | ✅ | ✅ | — |
| `POST /cards/:no/collect` | ❌ 40301 | ✅ | — |
| `GET /trajectory` | ⚠️ 仅本设备数据 | ✅ | — |
| `POST /feedbacks`、`PUT /me/tag-prefs` | ❌ 40301 | ✅ | — |
| `/admin/**` | ❌ | ❌ | ✅ 独立 RBAC + IP 白名单 |

- 会话：opaque session id（32 字节 CSPRNG）存 httpOnly/Secure/SameSite=Lax Cookie，Redis `sess:{id}` TTL 30 天滑动续期；PG `user_sessions` 做审计与强制下线 [假设 A5]。
- CSRF：写接口要求 `Origin`/`Referer` 同源校验 + 自定义头 `X-Requested-With`（SameSite=Lax 下已阻断跨站表单，双保险）。
- 越权防护：所有用户维度查询 **强制以 `ctx.user.id` 为过滤条件**，禁止接受前端传入的 `userId`（路由里不存在该参数）。
- 限流（**连抽后必须收紧，这是防刷的主要手段**）：
  - `POST /today/draw`：**20 次/分/用户** + **5 次/10 秒/用户**（突发窗口）。业务上每日最多有效抽卡 = 池容量（5 次 [假设 A8]），其余都是重试或恶意请求，因此限流阈值可以设得很紧。
  - 游客额外按 `device_id` + IP 双维度限流（游客可无成本创建会话，是刷接口的最低门槛入口）。
  - `POST /events` 60 次/分；全局按 IP 600 次/分；超限 `42901` + `Retry-After`。
- 越权：`/today/reading/:cardNo` 对应的 `GET /cards/{no}` 必须校验「该卡属于当日已抽卡组，或为历史已发布卡」，否则 `40302`——防止用户枚举 `cardNo` 提前读到当日池内还没抽到的卡。

**校验规则（handler 层，binding + 自定义 validator）**

```go
type PollReq struct {
    BlockID   int64  `json:"blockId"   binding:"required,gt=0"`
    OptionKey string `json:"optionKey" binding:"required,oneof=low optimal high"`
}
type FeedbackReq struct {
    Reason string   `json:"reason" binding:"required,oneof=not_interested too_hard already_known disagree_grade other"`
    Note   string   `json:"note"   binding:"max=200"`
    Tags   []string `json:"tags"   binding:"max=10,dive,max=32"`
}
type LibraryQuery struct {
    Grade  []string `form:"grade"  binding:"max=6,dive,oneof=verified consensus contested speculative legend fiction"`
    Cursor string   `form:"cursor" binding:"omitempty,base64url"`
    Limit  int      `form:"limit"  binding:"omitempty,min=1,max=30"`
}
```
校验失败统一 `40001` 并返回 `fields: [{field, rule, message}]`，不暴露内部字段名。

**日志（zap JSON，结构化）**

```json
{"ts":"2026-12-04T10:12:33.441+08:00","level":"info","msg":"http_access","traceId":"01HQ...","uid":10231,
 "route":"POST /api/v1/today/draw","status":200,"latencyMs":7,"bizDate":"2026-12-04","cardNo":42,
 "idemHit":false,"ua":"...","ip":"1.2.3.0/24"}
```
- `traceId` 由中间件生成（W3C traceparent 兼容），随响应头 `X-Trace-Id` 回传，前端错误态可复制（2.4）。
- 日志脱敏：IP 掩码到 /24，`zhihu_open_id` 只记 hash 前 8 位，**禁止记录 OAuth code / access_token / Cookie**。
- 审计日志单独表 `audit_log`：卡片状态流转、排期变更、撤稿、强制下线。

**监控告警（Prometheus + Grafana）**

| 指标 | 类型 | 告警阈值 |
|---|---|---|
| `http_request_duration_seconds{route}` | Histogram | **P99 > 400ms 持续 5min 预警**（留 100ms 余量给 [需-3]） |
| `http_requests_total{route,code}` | Counter | 5xx 比例 > 0.5% |
| `today_draw_total{result}` | Counter | `result=conflict` 占比 > 5%（多端竞争或幂等键复用错误）；`result=idem_replay` 突增说明前端 key 没按点击更新 |
| `today_draw_attempts` | Histogram | P99 > 2（发牌重试次数异常，池可能被并发打满） |
| `pool_exhausted_total` | Counter | 与 DAU 比值 > 60% 时提示池容量偏小 [假设 A8]，内容供给要加量 |
| `today_not_ready_total` | Counter | **> 0 即 P1 告警**（当日整池无卡可发） |
| `pool_stock_days` | Gauge | **< 7 天库存即告警**。连抽后一天消耗 5 张 [假设 A8]，7 天库存 = 35 张，配额极低 [需-7]，这是最容易先爆的指标 |
| `zhihu_quota_remaining` | Gauge | < 20% 告警；=0 时断路器打开 |
| `cache_hit_ratio{key=today}` | Gauge | < 0.95 排查 |
| `llm_slot_fill_fail_total` | Counter | 连续失败 → 暂停流水线，走人工 |

**异常处理原则**
1. `panic` 由 recover 中间件捕获 → 500 + `ERR_INTERNAL` + 记录堆栈，不向客户端暴露细节。
2. 外部依赖（LLM/知乎）异常**永不影响线上读写**（结构上已隔离，3.1 铁律 2）。
3. DB 不可用：今日卡读走 Redis 兜底（含完整卡片快照），写接口直接 503 + `Retry-After`，前端进入错误态可重试。
4. 所有 4xx 必须是「用户可理解 + 可操作」文案；5xx 统一兜底文案 + traceId。

### 3.6 缓存、队列与第三方依赖

**缓存设计**

| Key | 内容 | TTL | 失效方式 | 目的 |
|---|---|---|---|---|
| `pool:{bizDate}` | 当日候选池（`[{seq, cardId}]` + 各卡完整快照） | 到次日 05:00 | 编排/撤稿时主动 DEL | 今日页零 DB 读，P99 主力 |
| `drawn:{uid}:{bizDate}` | 该用户当日已抽 cardId 集合（Redis SET） | 到次日 05:00 | 抽卡成功后 SADD；miss 回 DB 重建 | 发牌与 `remaining` 的输入 |
| `card:{cardNo}:v{ver}` | 正文 blocks + sources | 7 天 | 版本号递增（内容发布即新 key，无需 DEL） | 正文不可变，命中率极高 |
| `user:today:{uid}:{bizDate}` | 该用户今日页渲染快照（drawState + drawnCards） | 到次日 05:00 | 抽卡成功后主动覆盖写 | 避免每次进页查 DB |
| `traj:{uid}` | 轨迹统计 | 60s | 自然过期 | 统计聚合较重 |
| `poll:{blockId}` | 各选项票数 | 300s | 投票后 INCR 并刷新 | 占比展示 |
| `idem:{key}` | 幂等结果 | 24h | 自然过期 | 3.4 |
| `rl:{dim}:{id}` | 令牌桶 | 窗口 | 自然过期 | 限流 |

- 缓存击穿：`pool:{bizDate}` 用 `singleflight` + 逻辑过期（提前 60s 异步续期），避免日切瞬间惊群。
- **兜底池机制** [需-15]：Redis 常备 `fallback:pool`（一组通过审核的常青卡，建议与池容量同量级）。当日池缺失或池内可用卡少于容量时，用兜底池**补齐到 `poolSize`** 并标记 `poolSource='fallback'|'mixed'`（埋点可区分）。
  相比 v0.1 的「兜底一张」，兜底池还解决了连抽特有的新问题：撤稿导致池被打出缺口时，用户会看到「还能抽 3 张但实际只剩 1 张」的数量不一致。补齐策略让 `poolSize` 与实际可发牌数始终相等。

**队列（MVP 阶段的取舍）**

MVP 不引入 Kafka/RabbitMQ：唯一的异步需求是埋点写入与计数校准，用 **Go 内存有界 channel + 批量落库（1000 条 / 2s flush）+ 进程退出时 drain** 即可，溢出时丢弃并计数告警。
→ 若后续埋点量级或跨服务消费出现，再切 Redis Stream（已预留 `event.Publisher` 接口）。
理由：引入 MQ 会增加一个必须高可用的组件，而当前没有「跨服务异步」或「削峰」的真实压力，与 MVP 阶段 [需-4] 不匹配。

**第三方依赖与守卫**

| 依赖 | 调用方 | 守卫 |
|---|---|---|
| 知乎 OAuth | `api`（登录时，线上链路） | 5s 超时 + 1 次重试；失败 → `40102` 并保留游客入口；回调 `state` 用 Redis 一次性校验（防 CSRF），`code` 不入日志 |
| 知乎开放接口 | **仅 `curator`** [需-7] | 令牌桶（按接口单独配额）+ 日计数器 + 断路器（连续 3 次 429/403 开路 1h）+ 全量响应落盘归档（避免重复消耗配额） |
| LLM | **仅 `curator`** [需-9] | 固定骨架 prompt + JSON Schema 强约束输出；校验失败重试 2 次后转人工；输出必过规则阈值与人工审核才能 `approved` |
| 对象存储 | 卡面配图（如有） | 预签名直传，服务端只存 key |

---

## 4. 接口契约草案

### 4.0 通用约定

- Base path：`/api/v1`，全部 `Content-Type: application/json; charset=utf-8`
- 统一响应包：`{"code":0,"message":"ok","data":{...},"traceId":"01HQ..."}`；`code != 0` 时 `data` 为 `null`（校验错误例外，带 `fields`）
- HTTP 状态码与业务码并用：HTTP 表达传输语义，`code` 表达业务语义
- 时间：ISO 8601 带时区（`2026-12-04T10:12:33+08:00`）；业务日期：`YYYY-MM-DD`
- 分页：**游标分页**（`cursor` + `limit`，返回 `nextCursor`），不提供 offset（归档量会持续增长，offset 深翻性能退化）
- 写接口：必须带 `Idempotency-Key`（UUID v4）
- 枚举值全部使用小写蛇形英文，中文展示文案由前端映射（后端额外下发 `gradeLabel` 便于对齐，但前端以枚举为准）

### 4.1 API 列表

| # | 方法 | 路径 | 用途 | 权限 | 幂等 | 对应交互稿 |
|---|---|---|---|---|---|---|
| 1 | GET | `/api/v1/me` | 当前身份与偏好 | 游客/登录 | — | `#tab-profile` |
| 2 | POST | `/api/v1/auth/guest` | 创建游客会话 | 公开 | ✅ | `先看看今日卡 / Preview as guest` |
| 3 | GET | `/api/v1/auth/zhihu/authorize` | 取 OAuth 跳转 URL + state | 公开 | — | `使用知乎账号登录` |
| 4 | POST | `/api/v1/auth/zhihu/callback` | code 换会话 | 公开 | ✅ | 交互稿缺此页，见 8.1-① |
| 5 | POST | `/api/v1/auth/claim-guest` | 游客轨迹合并 | 登录 | ✅ | `切换登录` / `轨迹同步中` |
| 6 | POST | `/api/v1/auth/logout` | 退出 | 登录 | ✅ | `#tab-profile` |
| 7 | **GET** | **`/api/v1/today`** | 当日卡组 + 剩余可抽数 | 游客/登录 | — | `today_draw_*`, `app_shell_*` |
| 8 | **POST** | **`/api/v1/today/draw`** | 抽一张（可重复调用直至池空） | 游客/登录 | ✅ 按 key | `抽今日卡 / Draw today's card` |
| 9 | **GET** | **`/api/v1/cards/{cardNo}`** | 卡片正文（blocks + sources） | 游客/登录（需已抽或为历史卡，否则 40302） | — | `topic_content_page_*` |
| 10 | GET | `/api/v1/cards` | 卡片库归档列表 | 游客/登录 | — | `#tab-library` |
| 11 | POST | `/api/v1/cards/{cardNo}/poll` | 内嵌思考投票 | 游客/登录 | ✅ | `卡片内嵌思考 · 选一项直觉` |
| 12 | POST | `/api/v1/cards/{cardNo}/collect` | 收藏/取消收藏 | 登录 | ✅ | `收藏 / 已收藏` |
| 13 | PUT | `/api/v1/cards/{cardNo}/progress` | 上报阅读进度 | 游客/登录 | ✅ | 建议新增（8.2） |
| 14 | POST | `/api/v1/feedbacks` | 「不感兴趣」反馈 | 登录 | ✅ | 交互稿缺失，[需-6] 要求 |
| 15 | GET | `/api/v1/trajectory` | 我的轨迹（统计 + 时间线） | 游客/登录 | — | `#tab-trajectory` |
| 16 | GET/PUT | `/api/v1/me/tag-prefs` | 正/负向标签管理 | 登录 | ✅(PUT) | 交互稿缺失，[需-5] 要求 |
| 17 | POST | `/api/v1/events` | 埋点批量上报 | 游客/登录 | — | — |

### 4.2 关键接口请求/响应示例

#### ① `GET /api/v1/today`

**`drawState=fresh`（当日还没抽，**绝不下发池内任何标题/分级**，见 3.3.1 规则 1）：**
```json
{
  "code": 0, "message": "ok", "traceId": "01HQX8...",
  "data": {
    "bizDate": "2026-12-04",
    "bizDateLabel": { "compact": "2026.12.04", "verbose": "2026年12月4日" },
    "drawState": "fresh",
    "poolSize": 5,
    "drawnCount": 0,
    "remaining": 5,
    "drawnCards": [],
    "justDrawn": null,
    "cardBack": { "cardNoLabel": "NO. ???", "brandMark": "ZHIHU · EXPLORE" },
    "almanac": { "solarTerm": "大雪", "lunarDate": "乙巳年十月十五" },
    "nextResetAt": "2026-12-05T04:00:00+08:00",
    "motion": { "cardFlipMs": 650, "cardExpandMs": 420 }
  }
}
```
> 注意 `cardBack.cardNo` 在 v0.2 中**不再下发真实卡号**。v0.1 单卡模型下提前给出卡号无害；连抽模型下卡号是连号的（池内 seq 递增），泄露第一张卡号等于泄露整池编号，用户可直接 `GET /cards/{no+1}` 枚举。改为占位 `NO. ???`，真实卡号在抽到后才出现。

**`drawState=partial`（已抽 2 张，还能抽 3 张）：**
```json
{
  "code": 0, "message": "ok", "traceId": "01HQX9...",
  "data": {
    "bizDate": "2026-12-04",
    "bizDateLabel": { "compact": "2026.12.04", "verbose": "2026年12月4日" },
    "drawState": "partial",
    "poolSize": 5,
    "drawnCount": 2,
    "remaining": 3,
    "justDrawn": { "cardNo": 43, "drawSeq": 2 },
    "drawnCards": [
      {
        "cardNo": 42, "cardNoLabel": "NO. 042", "drawSeq": 1,
        "drawnAt": "2026-12-04T08:14:02+08:00",
        "grade": "verified", "gradeLabel": "实证",
        "discipline": "认知科学", "subTopic": "注意力机制",
        "title": "为什么「心流」往往发生在任务难度略高于能力 4% 的时刻？",
        "summary": "前额叶皮层在恰到好处的挑战下会进入「瞬态低额叶」状态，自我监控退场，时间感随之压缩。",
        "readingMinutes": 3,
        "verifier": "知乎专业编辑部", "verifiedAt": "2026-12-02", "sourceCount": 2,
        "isCollected": false, "isWithdrawn": false,
        "readingProgress": { "maxPct": 100, "completed": true }
      },
      {
        "cardNo": 43, "cardNoLabel": "NO. 043", "drawSeq": 2,
        "drawnAt": "2026-12-04T08:19:41+08:00",
        "grade": "contested", "gradeLabel": "争议",
        "discipline": "认知科学", "subTopic": "技能习得",
        "title": "「10000 小时定律」的边界条件到底有多窄？",
        "summary": "原始研究样本仅覆盖小提琴学徒，跨领域外推在近十年重复实验中屡次失败。",
        "readingMinutes": 4,
        "verifier": "知乎专业编辑部", "verifiedAt": "2026-12-03", "sourceCount": 3,
        "isCollected": false, "isWithdrawn": false,
        "readingProgress": { "maxPct": 0, "completed": false }
      }
    ],
    "nextResetAt": "2026-12-05T04:00:00+08:00"
  }
}
```

**`drawState=exhausted`（今日 5/5 抽完）：** 结构同 `partial`，差异为 `remaining: 0`、`drawnCount: 5`、`drawnCards` 满池；前端据此切换到卡组回看视图并禁用 CTA。

**`drawState=not_ready`（当日整池未编排）：**
```json
{ "code": 0, "message": "ok", "data": {
  "bizDate": "2026-12-04", "drawState": "not_ready",
  "poolSize": 0, "drawnCount": 0, "remaining": 0, "drawnCards": [],
  "reason": "scheduling", "nextReadyAt": "2026-12-05T04:00:00+08:00" } }
```

#### ② `POST /api/v1/today/draw`

```http
POST /api/v1/today/draw
Idempotency-Key: 8f1c2b3e-6d0a-4c71-9f2e-5a7b0c1d2e3f
Content-Type: application/json

{ "client": "h5", "clientVersion": "1.0.0" }
```
成功 `200`：返回体与 `GET /today` 的 `partial`/`exhausted` 结构**完全一致**（当日全量快照 + `justDrawn` 指向新抽到的那张）。前端 `setQueryData` 直接整体替换，不做增量拼接（理由见 2.3）。
```json
{ "code": 0, "message": "ok",
  "data": { "drawState": "partial", "poolSize": 5, "drawnCount": 3, "remaining": 2,
            "justDrawn": { "cardNo": 44, "drawSeq": 3, "title": "睡眠剥夺如何系统性削弱前额叶的判断力？" },
            "drawnCards": [ { "...": "3 张完整卡片，按 drawnAt 升序" } ],
            "nextResetAt": "2026-12-05T04:00:00+08:00" } }
```

**幂等语义（v0.2 关键变更）**

| 场景 | Idempotency-Key | 结果 |
|---|---|---|
| 同一次点击的网络重试 | 复用同一 key | `200` + 回放上次响应 + `"idempotentReplay": true`，**不额外消耗一张卡** |
| 用户再次点「再抽一张」 | 新 key | `200` + 抽到新卡，`remaining` 减 1 |
| 同 key 但请求体不同 | 复用 key | `422 / 42201 ERR_IDEMPOTENCY_CONFLICT` |
| 多端并发各带新 key | 两个新 key | 两张不同的卡（唯一约束驱动重试下一张，见 3.4） |

> **v0.1 的 `repeated: true` 字段已废除。** 它表达的是「今天只能抽一张，你抽过了」，这个语义在连抽模型下不存在；若保留会与 `idempotentReplay` 混淆。

今日整池未编排 → `409`
```json
{ "code": 40903, "message": "今日卡组尚未发布", "data": null, "traceId": "01HQ..." }
```
当日池已抽空 → `409`（**新增错误码**）
```json
{ "code": 40904, "message": "今日卡组已抽完，明日 04:00 更新", "data": null, "traceId": "01HQ..." }
```
> 取舍：抽空返回 409 而非 200。与 v0.1「重复抽卡不报错」的理由不同——这里前端需要明确切到 `exhausted` 形态并禁用 CTA，用错误码表达比让前端自己比对 `remaining` 更不容易漏判。前端收到 40904 时不弹错误 Toast，只切形态（见 2.5）。

#### ③ `GET /api/v1/cards/42`

```json
{
  "code": 0, "message": "ok",
  "data": {
    "cardNo": 42, "cardNoLabel": "NO. 042",
    "sourceLabel": "来自今日探索卡 · NO. 042 · 2026.12.03",
    "grade": "verified", "gradeLabel": "实证",
    "gradeRationale": "核心机制拥有脑成像与行为实验双重支持，结论在重复实验中稳定。",
    "discipline": "认知科学",
    "title": "为什么「心流」往往发生在任务难度略高于能力 4% 的时刻？",
    "verifier": "知乎专业编辑部", "verifiedAt": "2026-12-02",
    "readingMinutes": 3,
    "readingBoundary": "本页由今日探索卡展开而成，不含评论区或「下一张」连续推送。",
    "isCollected": false,
    "blocks": [
      { "id": 9001, "seq": 1, "type": "lead",
        "payload": { "text": "1975 年，心理学家米哈里·契克森米哈伊提出「心流（Flow）」概念时注意到一个反直觉的现象……" } },
      { "id": 9002, "seq": 2, "type": "inline_poll",
        "payload": {
          "eyebrow": "卡片内嵌思考 · 选一项直觉",
          "question": "练习一项新技能时，哪种难度设定最容易让你忘记时间？",
          "options": [
            { "key": "low",     "label": "低于当前能力 15%，轻松完成" },
            { "key": "optimal", "label": "高于当前能力约 4%，需要全力以赴" },
            { "key": "high",    "label": "高于当前能力 30%，充满未知挑战" }
          ],
          "resultTitle": "实验结果吻合：4% 是最佳张力区间",
          "resultBody": "此时工作记忆被完全占满，内侧前额叶的「自我评判」活动暂时下调，执行控制网络接管。",
          "correctKey": "optimal"
        },
        "userVote": null,
        "distribution": null },
      { "id": 9003, "seq": 3, "type": "mechanism_card",
        "payload": { "title": "核心机制：瞬态低额叶假说", "body": "……" } },
      { "id": 9004, "seq": 4, "type": "conclusion", "grade": "verified",
        "payload": { "text": "挑战略高于能力时，注意资源被完全占用。" } },
      { "id": 9005, "seq": 5, "type": "conclusion", "grade": "consensus",
        "payload": { "text": "心流体验与内在动机正相关。" } },
      { "id": 9006, "seq": 6, "type": "conclusion", "grade": "contested",
        "payload": { "text": "「4%」是否为跨任务普适阈值仍有争议。" } }
    ],
    "sources": {
      "summary": "本卡结论基于 2 篇经同行评审的认知神经科学文献，由知乎专业编辑部完成交叉核查",
      "count": 2,
      "items": [
        { "seq": 1, "citation": "Dietrich, A. (2004). Neurocognitive mechanisms underlying the experience of flow. Consciousness and Cognition, 13(4), 746–761.", "url": null, "peerReviewed": true },
        { "seq": 2, "citation": "Csikszentmihalyi, M. (1990). Flow: The Psychology of Optimal Experience.", "url": null, "peerReviewed": true }
      ]
    }
  }
}
```
已投票时 `userVote` 与 `distribution` 有值：
```json
{ "userVote": "optimal", "distribution": { "low": 0.18, "optimal": 0.63, "high": 0.19, "total": 12840 } }
```

#### ④ `GET /api/v1/cards?grade=verified&grade=consensus&limit=20&cursor=eyJ...`

```json
{
  "code": 0, "message": "ok",
  "data": {
    "items": [
      { "cardNo": 42, "cardNoLabel": "NO. 042", "bizDate": "2026-12-03", "bizDateLabel": "今日",
        "grade": "verified", "gradeLabel": "实证",
        "title": "为什么「心流」往往发生在任务难度略高于能力 4% 的时刻？",
        "summary": "前额叶皮层在恰到好处的挑战下会进入「瞬态低额叶」状态……",
        "readingMinutes": 3, "isDrawn": true, "isCollected": false },
      { "cardNo": 41, "cardNoLabel": "NO. 041", "bizDate": "2026-12-02", "bizDateLabel": "12.02",
        "grade": "consensus", "gradeLabel": "共识",
        "title": "睡眠剥夺如何系统性削弱前额叶的判断力？",
        "summary": "……", "readingMinutes": 4, "isDrawn": true, "isCollected": true }
    ],
    "nextCursor": "eyJwdWJsaXNoZWRBdCI6IjIwMjYtMTEtMjgiLCJpZCI6Mzd9",
    "hasMore": true,
    "gradeFacets": { "verified": 12, "consensus": 9, "contested": 6, "speculative": 4, "legend": 3, "fiction": 2 }
  }
}
```

#### ⑤ `POST /api/v1/cards/42/poll`

```json
// 请求（header: Idempotency-Key）
{ "blockId": 9002, "optionKey": "optimal" }
// 响应 200
{ "code": 0, "message": "ok",
  "data": { "userVote": "optimal", "isCorrect": true,
            "distribution": { "low": 0.18, "optimal": 0.63, "high": 0.19, "total": 12841 } } }
// 已投过票 200（静默采用服务端值，前端不报错）
{ "code": 0, "message": "ok", "data": { "userVote": "low", "repeated": true, "distribution": { "...": "..." } } }
```

#### ⑥ `POST /api/v1/feedbacks`（anti-fave 负向信号入口）[需-5][需-6]

```json
// 请求
{ "cardNo": 40, "reason": "already_known", "note": "", "tags": ["刻意练习", "技能习得"] }
// 响应 200
{ "code": 0, "message": "ok",
  "data": { "accepted": true, "negativeTagsAdded": ["刻意练习"], "effect": "后续不再推送含该标签的卡片" } }
```

#### ⑦ `GET /api/v1/trajectory`

```json
{ "code": 0, "message": "ok",
  "data": {
    "stats": { "cardsRead": 14, "disciplines": 5, "streakDays": 6,
               "preferredGrades": [ { "grade": "verified", "gradeLabel": "实证", "ratio": 0.43 },
                                    { "grade": "consensus", "gradeLabel": "共识", "ratio": 0.29 } ] },
    "timeline": [
      { "cardNo": 42, "bizDate": "2026-12-03", "bizDateLabel": "今日", "title": "心流与 4% 挑战阈值", "grade": "verified", "maxPct": 100 },
      { "cardNo": 41, "bizDate": "2026-12-02", "bizDateLabel": "12.02", "title": "睡眠剥夺与前额叶判断", "grade": "consensus", "maxPct": 74 }
    ],
    "nextCursor": null,
    "guestNotice": null
  } }
```
> 统计口径统一为 `cardsRead / disciplines / streakDays / preferredGrades`，收口交互稿两端口径不一致（mobile「已阅读卡片/涉及领域」vs web「累计阅读卡片/涉猎学科/偏好可信度」）。`cardsRead` 口径已确认 [需-14]：按 `reading_progress.max_pct >= 80` 计。连抽后该数字日增最多 5，`streakDays` 仍按「当日至少抽过 1 张」计算。

### 4.3 字段说明与枚举

**`epistemic_grade`（六级，前端映射表必须与后端枚举一一对应）**

| 枚举 | 中文 | 色值 | icon 形状 | 语义 |
|---|---|---|---|---|
| `verified` | 实证 | `#1F7A5A` | 实心方 | 有可重复实验/实证支持 |
| `consensus` | 共识 | `#2F6BFF` | 实心方 | 学界主流共识 |
| `contested` | 争议 | `#C77A00` | 空心方（1.75px 描边） | 存在实质分歧 |
| `speculative` | 推测 | `#7A5AF8` | 虚线方 | 合理推演，缺直接证据 |
| `legend` | 传说 | `#8A8F99` | 波浪 | 历史记载/口述，难证实 |
| `fiction` | 虚构 | `#D94F8A` | 斜条 | 明确虚构作品设定 |

**字段类型与约束**

| 字段 | 类型 | 必填 | 约束/边界 |
|---|---|---|---|
| `cardNo` | int32 | ✅ | 1–999999；展示补零到 3 位（`NO. 042`） |
| `bizDate` | string(date) | ✅ | `YYYY-MM-DD`，Asia/Shanghai，日切 04:00 [假设 A2] |
| `bizDateLabel.compact` / `.verbose` | string | ✅ | 后端统一下发两种格式，**解决交互稿三套日期格式混用**（8.1-②） |
| `drawState` | enum | ✅ | **v0.2**：`not_ready` / `fresh` / `partial` / `exhausted`（原 `undrawn`/`drawn` 已废弃） |
| `poolSize` | int16 | ✅ | 当日可抽总数，0–20；默认 5 [假设 A8] |
| `drawnCount` | int16 | ✅ | 当日已抽数，`0 ≤ drawnCount ≤ poolSize` |
| `remaining` | int16 | ✅ | `poolSize - drawnCount`，服务端现算，前端不得本地自减 |
| `drawnCards[]` | array | ✅ | 按 `drawnAt` 升序；`fresh`/`not_ready` 时为空数组而非 `null` |
| `drawnCards[].drawSeq` | int16 | ✅ | 该用户当日第几次抽到（1-based），用于卡组条叙事与埋点 |
| `drawnCards[].isWithdrawn` | bool | ✅ | 抽到后该卡被撤稿；前端标「已下架」但仍可读 |
| `justDrawn` | object\|null | ✅ | 本次新抽到的卡（`GET /today` 时为 `null`）；决定卡台中央显示哪张 |
| `cardBack.cardNo` | — | ❌ | **v0.2 已移除真实卡号**，只给 `cardNoLabel: "NO. ???"`，防池内编号枚举 |
| `title` | string | ✅ | 8–60 字；前端 `text-balance`，移动端最多 3 行 |
| `summary` | string | ✅ | ≤120 字；移动端 `line-clamp-2` |
| `readingMinutes` | int16 | ✅ | 1–30 |
| `blocks[].type` | enum | ✅ | `lead/paragraph/mechanism_card/conclusion/inline_poll/quote/source_ref`；**前端遇未知 type 必须静默跳过**（前向兼容） |
| `blocks[].payload` | object | ✅ | 按 type 定形；前端按 type 做类型收窄 |
| `optionKey` | enum | ✅ | `low/optimal/high` |
| `reason` | enum | ✅ | `not_interested/too_hard/already_known/disagree_grade/other` |
| `note` | string | ❌ | ≤200 字；`reason=other` 时必填 |
| `cursor` | string | ❌ | base64url(`{publishedAt,id}`)；非法 → 40001 |
| `limit` | int | ❌ | 默认 20，最大 30 |
| `distribution` | object | ❌ | 各选项占比，和为 1±0.01；`total < 20` 时后端返回 `null`（样本过少不展示占比） |

**分页边界**：首页不传 `cursor`；`hasMore=false` 时 `nextCursor=null`；`cursor` 过期（卡片被撤稿）不报错，跳过缺失项继续返回。

### 4.4 错误码表

| HTTP | code | 常量 | 文案（面向用户） | 前端处理 |
|---|---|---|---|---|
| 400 | 40001 | `ERR_INVALID_PARAM` | 请求参数有误 | 展示字段级错误，不重试 |
| 400 | 40002 | `ERR_INVALID_CURSOR` | 翻页参数失效 | 清 cursor 重新加载首页 |
| 401 | 40101 | `ERR_UNAUTHENTICATED` | 登录状态已失效 | 清会话 + `<SessionExpiredSheet>` |
| 401 | 40102 | `ERR_OAUTH_FAILED` | 知乎授权未完成 | 回 `/welcome`，保留游客入口 |
| 401 | 40103 | `ERR_OAUTH_STATE_INVALID` | 授权已过期，请重新登录 | 同上，重新取 authorize URL |
| 403 | 40301 | `ERR_GUEST_FORBIDDEN` | 该功能需绑定知乎账号 | 就地软引导，**不跳转** |
| 403 | 40302 | `ERR_CARD_NOT_UNLOCKED` | 这张卡还没抽到 | 重定向 `/today`（当日池内卡）或 `/cards/:no`（历史卡） |
| 404 | 40401 | `ERR_CARD_NOT_FOUND` | 卡片不存在或已下架 | 空态 + 回卡片库 |
| 409 | 40901 | `ERR_IN_PROGRESS` | 操作处理中 | 退避 300ms 重试 1 次 |
| 409 | 40902 | `ERR_ALREADY_VOTED` | 已提交过选择 | 静默采用服务端结果 |
| 409 | 40903 | `ERR_TODAY_NOT_READY` | 今日卡组尚未发布 | 空态 + `nextReadyAt` |
| 409 | **40904** | **`ERR_POOL_EXHAUSTED`** | 今日卡组已抽完，明日 04:00 更新 | 切 `exhausted` 形态 + 禁用 CTA，**不弹错误 Toast** |
| 422 | 42201 | `ERR_IDEMPOTENCY_CONFLICT` | 请求冲突，请重试 | 换新 key 重试 |
| 429 | 42901 | `ERR_RATE_LIMITED` | 操作过于频繁 | 读 `Retry-After` 后重试 |
| 500 | 50000 | `ERR_INTERNAL` | 服务异常，请稍后重试 | 错误态 + traceId |
| 503 | 50301 | `ERR_DEPENDENCY_DOWN` | 服务维护中 | 错误态 + 重试 |

---

## 5. 关键流程时序说明

### 5.1 主流程：首次进入 → 游客预览 → 连抽两张 → 展开阅读 → 投票

```
用户      前端SPA            API(Gin)          Redis            PostgreSQL
 │  打开应用  │                  │                │                 │
 │──────────►│ GET /me          │                │                 │
 │           │─────────────────►│ sess:{id}?     │                 │
 │           │                  │───────────────►│ miss            │
 │           │◄─ 40101 ─────────│                │                 │
 │           │ 路由守卫 → /welcome                │                 │
 │ 点「先看看今日卡」              │                │                 │
 │──────────►│ POST /auth/guest {deviceId}       │                 │
 │           │─────────────────►│ INSERT users(is_guest=true) ─────►│
 │           │                  │ SETEX sess:{id}│                 │
 │           │◄─ 200 +Set-Cookie│                │                 │
 │           │ GET /today       │                │                 │
 │           │─────────────────►│ GET pool:2026-12-04 ────────────►│ (hit)
 │           │                  │ SMEMBERS drawn:{uid}:{date}      │
 │           │◄─ fresh, poolSize=5, remaining=5, cardBack{NO.???}  │
 │           │ 渲染牌堆 + CTA「抽今日卡」           │                 │
 │ 点卡背【第1张】                 │                │                 │
 │──────────►│ ① key1=randomUUID(); phase='flipping'，起 650ms 翻转  │
 │           │ ② POST /today/draw  Idempotency-Key: key1            │
 │           │─────────────────►│ SETNX idem:key1│                 │
 │           │                  │ deal: seq 最小且未抽 → card 42   │
 │           │                  │ INSERT user_card_draws ─────────►│ (uk_draw_user_card)
 │           │                  │ SADD drawn:{uid}:{date} 42       │
 │           │◄─ 200 partial, remaining=4, justDrawn{NO.042}       │
 │           │ ③ Promise.all([请求,动画]) → phase='settled'          │
 │           │ ④ aria-live「已抽取第 1 张：…，今日还可抽 4 张」        │
 │ 点「再抽一张（剩 4）」【第2张】    │                │                 │
 │──────────►│ ① key2=randomUUID()  ← 必须新 key，否则被幂等回放      │
 │           │ ② 已落定卡 150ms FLIP 入卡组条 → 牌堆顶卡进卡台        │
 │           │ ③ POST /today/draw  Idempotency-Key: key2            │
 │           │─────────────────►│ deal → card 43 │                 │
 │           │◄─ 200 partial, remaining=3, drawnCards=[42,43]      │
 │           │ 650ms 翻转 → phase='settled'        │                 │
 │ 点卡组条 NO.042                 │                │                 │
 │──────────►│ 记录该小卡 rect → prefetch GET /cards/42
 │           │ → navigate(/today/reading/42) → FLIP 420ms 四向展开   │
 │           │─────────────────►│ 校验 42 ∈ 当日已抽集合（否则 40302）│
 │ 选 B 选项  │                  │                │                 │
 │──────────►│ POST /cards/42/poll {blockId, optionKey:'optimal'}   │
 │           │─────────────────►│ TX: INSERT polls + UPSERT counters ►│
 │           │◄─ distribution ──│                │                 │
 │           │ grid-rows 0fr→1fr 展开结果块        │                 │
 │ 点「收起」  │ navigate(-1) → 反向 FLIP 回到卡组条中 NO.042 的位置   │
```

### 5.2 异常流程 A：抽卡接口失败

```
点卡背 → key=K1，phase='flipping' 起播动画
       → POST /today/draw (K1) 超时(8s) / 500
       → catch: phase='error'
       → 卡片反向转回卡背（150ms，不重播 650ms，避免"倒带"观感）
       → Toast「今日卡取不到，请重试」+ CTA 文案改为「重试抽卡」
       → 已抽卡组保持可见可读（失败只影响这一次抽卡）
       → 用户点重试：**复用 K1**
           ├─ 若上次其实已写库成功（响应丢失）→ 幂等回放，remaining 不会多扣一张
           └─ 若确实未写入 → 正常发牌
       → 成功后清空 K1；下一次主动抽卡生成 K2
```
> 这是连抽模型下唯一必须复用 key 的场景。实现上把 key 绑定在 mutation 实例而非页面状态上，重试走 TanStack Query 的同一 mutation，天然复用。

### 5.3 异常流程 B：同一用户双端并发抽卡（连抽版）

```
当日池：seq1→card42, seq2→card43, seq3→card44 ...
设备A: POST /today/draw (key=KA) ─┐
设备B: POST /today/draw (key=KB) ─┤ 同时到达，两端本地 drawn 集合都是空
                                  ▼
A: deal → seq1/card42 → INSERT(uid,42) → 成功 → 200 {justDrawn:42, remaining:4}
B: deal → seq1/card42 → INSERT(uid,42) → 23505 唯一冲突（uk_draw_user_card）
   → 捕获冲突，把 42 加入本地 drawn，attempt=2
   → deal → seq2/card43 → INSERT(uid,43) → 成功 → 200 {justDrawn:43, remaining:3}

结果：两端各抽到一张不同的卡，共消耗 2 张，无重复、无丢失
两端刷新后 drawnCards=[42,43] 完全一致（全量快照收敛）
重试上限 = poolSize，不会无界循环；today_draw_attempts 指标监控异常
前端连点由 phase 守卫拦在第一层（if phase==='flipping' return）
```
> 与 v0.1 的本质差别：v0.1 的并发结果是「两端看到同一张卡」（唯一冲突 = 幂等成功）；v0.2 的并发结果是「两端各得一张新卡」（唯一冲突 = 换下一张重试）。同一个 23505 错误码，处理语义完全相反，**这是代码评审的重点**。

### 5.4 异常流程 C：当日未编排 / 池内撤稿

```
日切 04:00 定时任务 → 读 daily_pool(biz_date=today) + 校验池内卡 status
  ├─ 池内 published 卡数 == 期望容量 → 写 pool:{date} 缓存，正常
  ├─ 池内 published 卡数 < 期望容量（部分撤稿/漏编排）
  │    → 用 fallback:pool 补齐到 poolSize，标记 poolSource='mixed' [需-15]
  │    → pool_stock_days 告警
  └─ 池为空或全部不可用
       → today_not_ready_total +1 → P1 告警（企微/钉钉机器人）
       → fallback:pool 整池替换，poolSource='fallback'
       → 兜底池也为空 → GET /today 返回 not_ready + nextReadyAt
                        前端渲染空态「今日卡组正在编排中」，不提供刷新诱导

运行中撤稿（运营操作）：
  PUT /admin/cards/43/withdraw
    → TX: 改 cards.status='withdrawn' + DEL pool:{date} + DEL card:43:*
    → 下一次 GET /today 重建缓存时该 seq 被跳过，poolSize 自动收缩或由兜底池补齐
    → 已抽到 43 的用户：记录保留，drawnCards[].isWithdrawn=true，正文仍可读
    → 未抽到的用户：发牌时 JOIN cards ON status='published' 天然跳过，无需补偿
```
> 连抽把撤稿从「当日开天窗」降级为「池少一张」，这是模型变更带来的意外收益；但代价是 `poolSize` 变成动态值，前端所有「N/M」文案必须用接口返回值渲染，不能写死 5。

### 5.5 异常流程 D：知乎 OAuth 中断

```
/welcome 点「使用知乎账号登录」
 → GET /auth/zhihu/authorize → {authorizeUrl, state}（state 存 Redis EX 10min，一次性）
 → 跳转知乎授权页
 ├─ 用户取消 → 回调带 error=access_denied
 │    → /auth/zhihu/callback 返回 40102 → 前端回 /welcome + 提示「已取消授权」+ 游客入口仍可用
 ├─ state 校验失败（过期/重放）→ 40103 → 重新取 authorizeUrl
 ├─ 知乎 token 接口 5s 超时 → 重试 1 次 → 仍失败 → 40102 + 记录 zhihu_oauth_fail 指标
 └─ 成功 → 查/建 users(zhihu_open_id) → 建会话
      → 若 Cookie 中存在游客 session → 自动调用 MergeGuest 事务（3.3.4）
      → 前端跳回 from 参数指定的页面（默认 /today）
         文案变为「知乎账号已登录 · 轨迹同步中」
```

### 5.6 离线内容生产流水线（curator，日/周级）

```
cron 每日 02:00
 ① 读 almanac_days(biz_date=today+14) → keyword_hints[]              [需-5][需-8]
 ② 配额守卫检查：zhihu_quota_remaining > 阈值？否 → 跳过本轮并告警   [需-7]
 ③ 知乎「关键词 → 推荐问题列表」采样（≤10 条/次，无分页），响应落盘归档
 ④ LLM 固定骨架槽位填充 → JSON Schema 校验 → 失败重试 2 次 → 转人工  [需-9]
 ⑤ 规则阈值过滤：来源数≥2、grade 可判定、gradeRationale 非空
 ⑥ 落 cards(status='pending_review') + card_blocks + card_sources + card_tags
 ⑦ 人工审核后台 → approved
 ⑧ 【一期】人工编排：运营在后台把 N 张 approved 卡拖入某日池
       → INSERT daily_pool(biz_date, seq=1..N, card_id, locked_by=运营ID)
       → 同事务 UPDATE cards.status='scheduled'
    【二期】antifave.Pick 打分选卡填池（3.3.3），表结构无需变更 [需-13]
 ⑨ pool_stock_days < 7 → 告警。连抽后日消耗 5 张 [假设 A8]，
    7 天库存 = 35 张；按知乎配额估算补货周期（见 7.1 风险 1）
```

---

## 6. 待确认问题

### 6.1 已关闭（v0.2 定稿依据）

| 编号 | 决议 | 落地位置 |
|---|---|---|
| Q1 | **抽卡不限次数**，每次抽一张当日未抽过的新卡 → [需-10]；候选池全站同一池 → [需-11] | 3.2 DDL、3.3.1、3.3.3、3.4、4.2 |
| Q2 | 游客留痕 + 登录合并 → [需-12] | 3.3.4、4.1 |
| Q3 | 已读口径 `max_pct ≥ 80` → [需-14] | 4.2-⑦ |
| Q4 | 接受兜底策略（升级为兜底**池**）→ [需-15]；anti-fave 权重问题随 [需-13] 延到二期 | 3.6、5.4 |
| Q5 | 兼容下限按 A 档（iOS≥15 / Android Chrome≥100）；OAuth 资质已具备 → [需-16] | 2.7、7.2 |
| Q6 | anti-fave 优先级下调，一期不实现 → [需-13] | 1.1、3.1、3.3.3、7.3 |

### 6.2 新增待确认（由连抽改动引出，按优先级）

| 优先级 | 编号 | 问题 | 为什么影响技术方案 | 可选方案 |
|---|---|---|---|---|
| P0 | **Q7** | **每日候选池放几张？** 本稿暂定 5 张 [假设 A8] | 这是连抽改动后唯一的 P0 未知量，直接决定内容消耗速率与一期能否上线。知乎配额日额度个位~十位 [需-7]，5 张/天 = 月需 150 张，按当前采集能力很可能供不上。数据库与接口不受影响（配置项），受影响的是**内容供给可行性** | A. 5 张/天（本稿默认，需确认采集能力能跟上）<br>B. 3 张/天（折中，月需 90 张）<br>C. 不固定容量，池内有多少抽多少（`poolSize` 完全由编排决定，前端已按动态值实现） |
| P1 | **Q8** | 抽卡顺序是**固定 seq** 还是**按用户随机**？ | 固定顺序下同日所有用户第 N 张一致，客服可复现、内容可做叙事编排；随机需按 `hash(uid, bizDate)` 洗牌，排查问题时难复现 | A. 固定 seq（本稿默认 [假设 A9]）<br>B. 按用户随机洗牌<br>C. 第 1 张固定（当日主推），其余随机 |
| P1 | **Q9** | 今日页跨日后是否保留昨日卡组？ | 决定 `GET /today` 是单日查询还是日期范围查询，以及卡组条的数据量上限 | A. 不保留，次日清零，昨日卡进卡片库（本稿默认 [假设 A10]）<br>B. 保留最近 N 日卡组（需改接口为范围查询）|
| P2 | **Q10** | 知乎 OAuth 具体参数（client_id、scope 清单、回调域名、是否需要 UnionID） | 登录链路可先用配置占位开发，但联调前必须到位；scope 决定能否拿到头像昵称，影响 `/me` 展示 | 等待你后续单独提供 [需-16] |
| P2 | **Q11** | 抽空后是否需要「明日提醒」能力？ | 若需要，要加订阅表 + 推送通道（微信模板消息/Web Push），属于新增模块而非改动 | A. 一期不做（本稿默认）<br>B. 一期做站内提醒开关（仅落库，不实际推送）<br>C. 一期接推送通道 |

---

## 7. 风险、依赖与建议实施顺序

### 7.1 风险清单

| 级别 | 风险 | 影响 | 缓解措施 |
|---|---|---|---|
| 🔴 **最高** | **连抽把内容消耗放大 5 倍**，与知乎配额极低 [需-7] 直接冲突 | 原来 1 张/天、14 天库存 = 14 张；现在 5 张/天 [假设 A8]、同样 14 天 = **70 张**。按日额度个位~十位估算，攒够首批库存的周期可能长于整个开发周期，**这会成为上线的实际阻塞项，而不是技术问题** | ① 先用 `[待确认 Q7]` 确认池容量，必要时降到 3 张；② 接受「池容量动态」（Q7 选项 C），有多少抽多少，不承诺固定张数；③ 人工补稿通道必须一期就有，不能只依赖采集；④ `pool_stock_days < 7` 告警 + 兜底池 [需-15]；⑤ 历史卡在卡片库可读，是天然的内容复用面 |
| 🔴 高 | **知乎接口日配额个位~十位、单次≤10 条、无分页** [需-7] | 补货极慢；一旦断供，池无法续期 | 配额守卫 + 全量响应归档（不重复消耗）+ 断路器 + 人工补稿 |
| 🟡 中（**原为高，连抽后降级**） | 单日内容故障的影响面 | 连抽后撤稿一张只是 `poolSize` 减 1，不再直接开天窗；只有整池不可用才中断 | 日切前 4h 预检（校验次日池内卡 status=published 且 blocks 完整）+ 兜底池 + P1 告警 |
| 🟡 中（**连抽新增**） | **幂等键语义反转带来的资损级 bug 风险** | 若前端跨点击复用 key → 用户点「再抽一张」没反应；若同一次点击的重试换了新 key → 一次点击消耗两张卡。后者在内容配额极紧的背景下是真实资损 | ① 3.4 的取舍表与 5.2/5.3 写明两种场景；② 后端加 `today_draw_total{result=idem_replay}` 指标，突增即说明前端 key 策略错了；③ 前端单测覆盖「超时重试只扣一张」「连续两次主动抽卡得两张不同卡」两条 case（2.7 验收项 3） |
| 🟡 中 | LLM 开放域生成在专业内容上出错（分级误判、文献臆造）[需-9] | 认知分级是产品核心信任资产，一次错误伤害极大 | 固定骨架 + 槽位；来源数≥2 硬门槛；**人工审核为发布必经环节**；界面以「知乎专业编辑部核查」人工编选口径呈现 |
| 🟡 中 | 交互稿存在功能性缺陷（Web 卡面不可见、溯源默认展开、投票默认选中），若照抄即带入线上 | 返工 | 8.1 清单逐条修正并纳入 CR checklist |
| 🟡 中（**连抽新增**） | **交互稿没有任何「多张卡」形态**：13 个页面的今日页永远只有一张卡，且卡面明文写「每天仅抽取一张，不设重复抽取」 | 卡组条、`N/M` 计数、抽空态三处无设计稿可依，开发会各自发挥 | 按 2.2 / 2.6.6 的方案实现，视觉复用卡片库条目样式；交互稿相关文案必须同步改掉（8.1-⑯），否则线上会出现「提示说只能抽一张，按钮却写再抽一张」的自相矛盾 |
| 🟡 中 | Noto Sans SC 全量字体 >8MB，首屏拖垮 LCP | 与 P99/首屏目标冲突 | `local('PingFang SC')` 优先 + `unicode-range` 分片 + `font-display: swap` |
| 🟡 中 | 420ms 四向展开若用整卡 scale，正文在低端机掉帧/文字拉伸 | 核心仪式感受损 | FLIP 方案（2.6.2）+ 仅 transform/opacity + 低端机自动降级 |
| 🟢 低 | 游客合并事务跨 5 表；连抽后合并从「同日二选一」变成「卡级并集」，边界 case 变多 | 数据歧义 | Repeatable Read + `ON CONFLICT (user_id, card_id) DO NOTHING` + 单测覆盖「两边抽过同一张」「两边抽的卡互不相同」「一边满池一边空」等组合 |

### 7.2 外部依赖与阻塞关系

| 依赖 | 阻塞的工作 | 最晚需要时间 |
|---|---|---|
| **池容量决议** `[待确认 Q7]` | 内容采集计划、库存目标、`pool_stock_days` 告警阈值 | **第 1 周（最高优先级，决定内容供给可行性）** |
| 知乎 OAuth 应用参数 + 回调域名 `[待确认 Q10]` | 登录链路联调（可用配置占位先行开发） | 开发第 2 周末 |
| 知乎开放接口密钥与配额明细 | curator 采集流水线 | 第 1 周（需实测配额反推周期 [需-7]） |
| LLM 服务端点与额度 | 槽位填充 | 第 2 周 |
| 域名 / HTTPS / 部署环境 | 真机联调、Cookie Secure 验证 | 第 3 周 |
| **首批 ≥70 张已审核卡片**（5 张/天 × 14 天 [假设 A8]） | 全链路演示与验收 | 第 4 周（若 Q7 降为 3 张则为 42 张） |

### 7.3 建议实施顺序（前后端可并行）

**第 0 周：契约冻结（必须先做，否则并行会返工）**
- 后端产出 OpenAPI 3.1 yaml（即第 4 章）→ 前端用 `openapi-typescript` 生成 TS 类型 + Mock Service Worker 桩数据
- 统一 `exploration_card_design_system.md` 的 tailwind config 为 npm 内部包，前端双端共用
- 交付物：`api/openapi.yaml`、`packages/design-tokens`、`packages/api-types`

| 周 | 前端（1–2 人） | 后端（1–2 人） | 汇合点 |
|---|---|---|---|
| W1 | AppShell + 四 tab 响应式骨架（rail/bottom nav）、设计 token 落地、`<GradeBadge>` `<ExplorationCard>` `<AsyncBoundary>` 原子层 | 工程脚手架（Gin + 分层 + zap + prom）、DDL 迁移（**含 `daily_pool` 与新唯一约束**）、`/me` `/auth/guest` `/today`（读路径 + Redis 双键） | 游客会话 + 今日页读接口打通（四种 drawState 都能返回） |
| W2 | **抽卡仪式 + 连抽**（650ms 3D、150ms 卡台归位 FLIP、skip、reduced-motion 双来源、乐观起播、幂等键按点击生成、`<DrawnCardsStrip>`、抽空态） | `/today/draw` 发牌算法 + 幂等中间件 + 有界重试、OAuth 授权/回调、游客合并事务 | **抽卡端到端，必须覆盖：超时重试只扣一张 / 连抽两次得两张 / 双端并发各得一张 / 池空 40904** |
| W3 | **四向展开 FLIP + 阅读页**（BlockRenderer、InlinePoll、SourcesSection、Web aside、进度条）；从卡台与卡组条两处进入 | `/cards/{no}`（blocks + sources + 缓存版本号 + **40302 越权校验**）、`/poll`（事务 + 计数器）、`/collect`、`/progress` | 阅读 + 投票闭环；枚举未抽卡号被正确拒绝 |
| W4 | 卡片库（筛选 + 游标分页 + IntersectionObserver）、轨迹页、我的页 | `/cards` 列表 + facets、`/trajectory` 聚合（按 [需-14] 口径）、`/feedbacks`（只落库）、埋点 `/events` 批量写 | 四 tab 全通 |
| W5 | 埋点接入（含 `drawSeq`/`pool_exhausted`）、性能优化（字体分片、code-split、Lighthouse 调优）、无障碍（焦点锁定、aria-live 连抽播报）、四断点回归 | curator 流水线（配额守卫 + 断路器 + LLM 槽位 + 规则过滤）、**人工编排后台（拖卡入池）**、日切预检 + 兜底池补齐 | 内容库存达标（Q7 决议后的目标张数） |
| W6 | 2.7 验收标准逐条验证、弱网/断网/降级演练 | 压测（P99 < 500ms 验证，重点压发牌路径）、监控看板与告警、故障演练（撤稿/整池缺失/DB 抖动） | 验收评审 |

> 关键路径：**契约冻结 → 今日页读接口 → 抽卡仪式与连抽 → 四向展开**。卡片库/轨迹/我的三 tab 可完全并行，不阻塞主流程。
>
> **anti-fave 不在以上 6 周内** [需-13]。二期开工时的工作量预估：`antifave.Pick` 实现 + 编排任务改造 + 负向标签管理页 + `/me/tag-prefs` 接口，约 1.5 周；表结构与索引本期已就位，无需数据迁移。

---

## 8. 交互稿问题清单（必须在开发前收口）

### 8.1 功能性缺陷与不一致（照抄即带入线上）

| # | 问题 | 证据 | 技术建议 |
|---|---|---|---|
| ① | **缺 OAuth 回调页**。`zhihu_oauth_entry_*` 两个文件按钮零 handler，无 `/auth/callback` 屏、无授权中 loading、无失败页、无 scope 说明 | `zhihu_oauth_entry_web` 纯静态；`mobile_h5_demo` 的 `enterFlow('zhihu')` 直接切屏 | 新增 `/auth/zhihu/callback` 路由（纯 loading + 失败兜底），文案复用 `<ErrorState>`；失败必须保留「先看看今日卡」出口 |
| ② | **日期格式三套混用**：`2026.12.03`（mobile）/ `2026年12月3日 · 星期四`（web）/ 内容页无日期 | `today_draw_mobile` vs `today_draw_web` vs `topic_content_page_mobile` | 后端统一下发 `bizDateLabel.compact` + `.verbose`，前端按断点取，不在前端拼日期格式 |
| ③ | **投票 B 选项默认选中** | `topic_content_page_mobile` 选项 B 带选中态 | 改为无默认选中。默认选中会污染投票分布，且与「选一项直觉」语义冲突 |
| ④ | **无任何状态持久化**：刷新即回到未登录 + 未抽卡；`reducedMotion`、登录态、已抽卡均不落盘 | `mobile_h5_demo` 全文无 localStorage/sessionStorage/fetch | 登录态与已抽卡由后端判定（`GET /today`）；仅 `reducedMotion`/`fontScale` 落 localStorage |
| ⑤ | **双端导航语义不一致**：mobile 用 `role=tablist`+`aria-selected`，web 用 `aria-current=page`；且 tab 面板无 `role=tabpanel`/`aria-controls` | `app_shell_4_tabs_mobile` vs `_web` | 统一为多路由 `nav > a[aria-current="page"]`，视觉形态各自保留 |
| ⑥ | **协议文案三套**：隐私政策/隐私协议、用户协议/服务条款 | OAuth 页 / mobile demo / web 弹窗 | 以法务口径定稿一套文案 + 一组 URL，抽为 i18n 常量 |
| ⑦ | **Web 卡面抽卡后不可见**（功能性 bug）：`#web-card-front` 的 `opacity-0 pointer-events-none` 从未移除 | `web_desktop_demo` | 统一用 `backface-visibility: hidden`，禁止用 opacity 控正反面 |
| ⑧ | **Web 溯源默认展开**，首次点「展开文献」反而收起 | `topic_content_page_web` `#web-sources-detail` 初始无 `hidden` | 默认收起；展开态由 `aria-expanded` 单一来源驱动 |
| ⑨ | **「收起」「轻触展开阅读」未接线**，内容页与 app shell 之间无任何 `<a href>` | `topic_content_page_mobile`、`app_shell_4_tabs_*` | 改为真实路由跳转（2.1-①），`navigate(-1)` 支持物理返回键 |
| ⑩ | **三 tab 为占位页**（卡片库/我的轨迹/我的 只有一句「演示占位页」说明） | `app_shell_4_tabs_*` | 按 4.2-④⑦ 的契约补齐；卡片库字段双端统一（mobile 也下发 summary，用 line-clamp 控制显示） |
| ⑪ | **reduced-motion 实现缺失**：5 个动效文件均无 `@media (prefers-reduced-motion)`，web demo 也缺；规格文档却明确要求支持系统设置 | `today_draw_*`、`4_direction_expansion_*`、`web_desktop_demo` | 按 2.6.3 双来源实现，媒体查询与应用内开关都必须生效 |
| ⑫ | **弹窗无 `role="dialog"`、无焦点管理、无 ESC/遮罩关闭** | `web_desktop_demo` `#web-auth-modal` | 用无障碍 Dialog 原语（focus trap + ESC + `aria-modal`） |
| ⑬ | **摘要文案三版本不同**，标题在不同文件有「略高 4%」/「略高于能力 4%」/多「往往」等差异 | 跨 6 个文件 | 文案以后端 `cards` 表为单一来源，前端不内置任何业务文案 |
| ⑭ | **Tailwind 运行时 CDN**（13 文件全部） | 全部文件 `cdn.tailwindcss.com` | 生产改构建期编译，否则 FOUC + 首屏阻塞与 [需-3] 冲突 |
| ⑮ | **动效 token 定义了却未使用**：`app_shell`/`topic_content_page` 四个文件声明了 `card-flip 650ms` 等 token 但页面内未引用 | `app_shell_4_tabs_*`、`topic_content_page_*` | token 收敛到共享包，组件只消费 token，不重复声明 |
| ⑯ | **【v0.2 新增，优先级最高】交互稿与「不限次数抽卡」[需-10] 正面冲突**：卡面提示写死「每天仅抽取一张，不设重复抽取」；`NO. 042 · 今日唯一`、`今日唯一卡片`、`每日一张`、`双端同构导航 · 每日唯一一张卡`；设计系统 `Single-Card Discipline` 明确「No next card button」 | `today_draw_mobile`（`每天仅抽取一张，不设重复抽取`）、`today_draw_*`（`NO. 042 · 今日唯一`）、`zhihu_oauth_entry_mobile`（`每日一张`）、`app_shell_4_tabs_web`（`每日唯一一张卡`）、`mobile_h5_demo`（`今日唯一卡片`）、`exploration_card_design_system.md` | **必须同步改稿或改文案，否则线上自相矛盾**。建议替换口径：`每天 N 张 · 抽完明日更新`、`NO. 042 · 今日第 1 张`、卡组条标题 `今日卡组 2/5`。设计系统的 `Single-Card Discipline` 一节需改写为 `Bounded-Pool Discipline`（有限池、无信息流、无评论），保留「不做无限流」的产品纪律，只放开当日张数 |
| ⑰ | **【v0.2 新增】交互稿无多卡形态**：今日页只有单卡舞台，无卡组条、无 `N/M` 计数、无抽空态 | 13 个文件均无 | 按 2.2 / 2.6.6 实现；若需要正式设计稿，这是唯一需要补稿的页面 |

### 8.2 交互稿缺失的异常流程（本方案已补齐设计，需业主确认是否纳入一期）

| 缺失 | 补齐方案 | 一期必要性 |
|---|---|---|
| 加载态 / 骨架屏（13 文件零痕迹） | `<TodaySkeleton>` 等，锁定尺寸防 CLS（2.5） | ✅ 必须 |
| 错误态 / 重试 / Toast | `<ErrorState>` + traceId（2.4、2.5） | ✅ 必须 |
| 空态「今日卡组正在编排中」 | `drawState=not_ready` 对应空态 + `nextReadyAt`（5.4） | ✅ 必须 |
| **抽空态「今日 N/N 已抽完」** | `drawState=exhausted` 卡组回看视图 + 禁用 CTA（2.5） | ✅ 必须（连抽新增，与空态必须区分） |
| **当日卡组条** | `<DrawnCardsStrip>`（2.2 / 2.6.6） | ✅ 必须（连抽新增） |
| 游客权限受限态 | 就地软引导，不跳转（40301） | ✅ 必须 |
| 阅读进度条 | `<ReadingProgressBar>` + `PUT /progress` | ✅ 必须（[需-14] 已读口径依赖它，且卡组条要显示每张的已读角标） |
| 「不感兴趣」反馈入口 | 阅读页底部 + 理由单选（4.2-⑥） | ⚠️ 建议（一期只落库留存信号，二期 anti-fave 消费 [需-13]） |
| 负向标签管理面板 | `/me` 页 `<AntiFaveTagPanel>` | ❌ 二期（[需-13] 优先级下调） |
| 历史卡阅读入口 | 卡片库条目可点 → `/cards/:cardNo` | ✅ 必须（连抽后卡片库日增约 5 张 [假设 A8]，是主要内容复用面） |
| 离线 / 弱网 | Service Worker 缓存今日卡正文，离线可重读已抽卡 | ❌ 二期 |
| 分享 | 交互稿无分享，产品纪律上也未要求 | ❌ 不做（[需-10]） |
