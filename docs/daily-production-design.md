# 每日内容生产计划（v2 · 基于 main@5ba3a77）

> 状态：可执行计划（已按最新主干代码与 7 项决策修订）
> 目标：每天 21:00 由 Agent 从知乎采集并生产，23:40 前后完成编排与预发布，00:00 自动上新。
> 基线：`main` @ `5ba3a77`（含「每日十抽 + 阅读历史 + 随机发牌 + 默认卡面」）
> 前版：本文 v1（基于 `8fe16a9`）已被本版取代。

---

## 实现状态（2026-12-06）

已在 `main` 之上落地可运行的 `cmd/curator`：

- `store.CuratorStore` 端口 + PG/SQLite 双实现；新增 `generation_runs` / `evidence_items` / `card_evidence`。
- `cards` 增加 `origin` / `run_id` / `content_hash`；`daily_pool` 改为 `(biz_date, card_id)` 唯一，支持跨天复用。
- 预发布：`PublishPoolAt` 把 `published_at` 写成目标日 00:00；`PublishedCards` / `GradeFacets` 增加 `published_at <= now()` 过滤，未来卡不会提前进卡片库。
- `internal/zhihucli`：hot / search zhihu / search global / quota；`internal/llm`：OpenAI 兼容客户端。
- `internal/curator`：采集 → 写作 → 12 项确定性 QC → 入库 → 新鲜/复用编排 → 预发布 → 抽样复核；`-fixture` / `-dry-run` 可离线验证。
- `cmd/curator`：`doctor` / `run` / `status` / `collect`；`deploy/curator.cron` + `deploy/curator.env.example`。
- 离线通道：`collect -out evidence.json` 导出真实证据 → agent 写 `drafts.json`（用 `sourceUrls` 引用证据）→ `run -evidence -drafts` 回放，复用同一套 QC/入库/编排/发布，不依赖外部 LLM。
- v0.5 优先级：`cards.priority`（预置 0 / Agent 1）；`dealOrder` 按优先级分组，预置卡整组先发；池默认 5 预置 + 15 Agent。
- v0.5 文字版：Agent 卡改三幕 `story_stage` + 双投票 + `editorial`（无封面），卡面走文字封面，不再回退卡背图。

与设计稿的差异（先跑起来，后续补）：

1. Reviewer Agent 未接入，改为「全量规则 QC + 发布后 20% 抽检」；抽检结果写 `data/runs/<date>/review.json`。
2. 未建 `topic_candidates` 表：选题在 run 内完成，去重依赖 `content_hash` 与近 30 天 URL。
3. 复用只做了池级索引与候选查询；`user_card_reads` 的「已读不再发」保持不变，所以老用户仍不会重复抽到旧卡。
4. Docker 镜像打包未做，先在宿主机用 cron 跑二进制。
5. `CURATOR_GLOBAL` 默认关闭以省配额；需要外部权威来源时显式开启。
6. 采集前会读 `zhihu quota` 并按 `zhihu_search` 剩余额度收缩议题数（实测账号为 10/日），
   因此单日新鲜卡上限约 10 张；池子剩余名额由复用卡补齐。

---

## 0. 决策已锁定

| # | 决策 | 落地方式 |
|---|---|---|
| D1 | 知乎配额够用 | 默认目标 **20 张新鲜卡/天**；配额守卫仍保留，只作为异常熔断，不参与日常降级 |
| D2 | 允许跨天复用 | 删除 `uk_daily_pool_card`，改为 `(biz_date, card_id)` 唯一；复用卡只补缺口，不替换新鲜卡 |
| D3 | 自动 QC + 人工抽检 | 全量规则校验 + Reviewer Agent；通过即发布，按 `REVIEW_SAMPLE_RATE` 抽检入队 |
| D4 | 署名「卡思」 | 生成卡 `verifier='卡思'`；种子卡保留原署名，不改历史数据 |
| D5 | 封面已有默认 | 新卡不依赖图片，走 `editorial-face-plain` 文字卡面；`editorial` block 可选 |
| D6 | 直答只作参考 | `zhihu answer` 结果不进 `card_sources`，只可作为写作背景 |
| D7 | 以最新 main 为准 | 所有改动基于 `5ba3a77`，不假设旧版语义 |

---

## 1. 最新代码带来的四个硬约束（计划必须服从）

### 1.1 每人每日最多 10 抽，而池子是 20 张

`domain.DailyDrawLimit = 10`，`DealDraw` 在事务内校验；前端已下发 `dailyLimit` / `availableCount`。

- 结论：**池容量 ≠ 单人消耗**。20 张池服务的是「多人份」：一个满勤用户一天最多 10 张。
- 对生产的要求：**每天至少有 10 张该用户没读过的新卡**，否则满勤用户会提前 `caught_up`。
- 因此新鲜卡不是「20 张里的一部分」，而是**下限 10、目标 20**。

### 1.2 阅读历史会永久排除已读卡

- `user_card_reads` 唯一键 `(user_id, card_id)`；`Draw` 把已读卡并入 `drawn` 集合跳过；`OpenReading` 在明确打开正文时落历史。
- 结论：**跨天复用对「已读过这张卡」的用户无效**。复用只能服务没读过的人（新用户、低频用户、以及抽到没读的卡）。
- 所以 D2 的复用是「池级复用 + 兜底供给」，不是「老用户能再看一遍」。若要后者，必须改 `DealDraw` 的排除规则（见 §7.4，列为 P3 可选）。

### 1.3 抽卡唯一键已经放宽，只剩池级唯一索引挡路

- 旧 `uk_draw_user_card` 已被迁移 `20261206_read_history_daily_ten` 替换为 `uk_draw_user_date_card_idx(user_id, biz_date, card_id)`。
- 现在唯一阻止复用的只有 `daily_pool` 上的 `uk_daily_pool_card`。**复用改造只剩一个索引 + 一段候选查询。**

### 1.4 `DailyPool` 回退到最近一期，零点切换天然成立

```sql
-- 现状（PG / SQLite 同构）
WHERE p.biz_date = (SELECT MAX(biz_date) FROM daily_pool WHERE biz_date <= $2)
```

- 没有当日池时继续用最近一期，`not_ready` 实际只在「从来没有过任何池」时出现。
- 结论：**00:00 上新 = 提前写好 D+1 的池**；不需要午夜跑任务，也不会因为发布晚而空窗。
- 唯一要补的是「未来卡提前泄露到卡片库」：`/cards` 列表与 `GradeFacets` 目前只看 `status`，需要加 `published_at <= now()`。

---

## 2. 产能模型

| 指标 | 默认值 | 说明 |
|---|---|---|
| `POOL_TARGET` | 20 | 对齐产品「每天 20 张」 |
| `DAILY_DRAW_LIMIT` | 10 | 代码常量，生产不配 |
| `FRESH_TARGET` | 20 | 新鲜卡目标；配额紧张时降到 15（仍高于 10） |
| `MIN_AVAILABLE` | 10 | 任何用户当日可抽上限；池内可用卡低于此值即告警 |
| `RECYCLE_MAX_RATIO` | 0.3 | 复用卡最多 6 张，避免整期观感变旧 |
| `RECYCLE_COOLDOWN_DAYS` | 45 | 同一张卡两次入池的最小间隔 |
| `POOL_MIN` | 8 | 发布兜底线；低于此值不发布，沿用上一期 |

供给公式：

```
发布池 = 新鲜卡(目标 20) + 复用卡(缺口，≤6，冷却 ≥45 天)
若 新鲜卡 < MIN_AVAILABLE(10) 且 无复用可补 → 不发布，沿用上一期并告警
```

> 复用卡在 `AvailableCount` 里对已读用户计 0，所以它**不能**用来凑满勤用户的 10 张。排期时先保证新鲜卡 ≥10，再谈复用。

---

## 3. 架构与职责

```
21:00 cron
  └─ curator run --target-date D+1
       ① collect   知乎 CLI：hot → search zhihu → question answers（配额守卫 + 归档）
       ② plan      去重、学科/分级配额、新鲜/复用候选
       ③ write     Writer Agent × N（基于证据包，输出 Issue JSON）
       ④ qc        规则校验 + Reviewer Agent + 抽检入队
       ⑤ ingest    单卡事务写 cards / card_blocks / card_sources
       ⑥ pool      ReplaceDailyPool(D+1)：新鲜卡 scheduled + 复用卡保持 published
       ⑦ publish   PublishPoolAt(D+1, D+1 00:00)
API（只读）：/today 按 biz_date 取池；/cards、facets 过滤 published_at <= now()
```

| 角色 | 负责 | 不负责 |
|---|---|---|
| Agent（Planner / Writer / Reviewer） | 选题、写作、复核建议 | 引用真伪、入库、发布 |
| Go curator | 采集、预算、去重、校验、回填引用、事务、编排、发布、告警 | 内容创意 |
| API | 只读已发布且已到时间的卡 | 任何内容写入 |

---

## 4. 时间线

| 时刻 | 动作 | 失败策略 |
|---|---|---|
| 20:55 | 预检：run 是否已存在、配额、库存、锁 | 已成功 → 退出 |
| 21:00 | collect | 单次失败重试 1 次；额度错误不重试 |
| 21:20 | plan（新鲜 + 复用候选） | 候选不足 → 降低目标 |
| 21:30 | write（并发 3~5） | 单卡失败隔离 |
| 22:40 | qc | 失败卡入抽检队列，不阻塞 |
| 23:10 | ingest | 单卡事务回滚，可重跑 |
| 23:20 | pool（新鲜 + 复用补齐） | < `POOL_MIN` → 不写池 |
| 23:40 | publish（`published_at=D+1 00:00`） | 失败 → 23:55 重试，00:10 补偿 |
| 00:00 | 读侧按日期自动切换 | 无任务 |

硬 deadline 23:30：之后只允许「复用/库存兜底 + 发布」，不再发起新的 LLM 请求。

---

## 5. Agent 设计（沿用 v1，按新约束收紧）

### 5.1 证据先行

curator 一次性采集并落 `evidence_items`，Writer 只从证据包里选 `sourceIds`，每卡最多补搜 1 次。这样配额可控、结果可回放。

### 5.2 输出契约

```json
{
  "issueDate": "2026-12-07",
  "issue": "第 012 期",
  "cards": [{
    "title": "…",
    "shortTitle": "…",
    "discipline": "认知科学",
    "subTopic": "注意力机制",
    "grade": "verified",
    "gradeRationale": "…",
    "summary": "…",
    "readingMinutes": 3,
    "lead": "…",
    "mechanism": {"title": "…", "body": "…"},
    "conclusions": [{"grade": "verified", "text": "…"}],
    "poll": {"question": "…", "options": ["A", "B", "C"], "correctIndex": 1, "resultBody": "…"},
    "sourceIds": ["ev_1024", "ev_1027"],
    "editorial": {"eyebrow": "认知科学", "imageNote": "机制演绎"}
  }]
}
```

Go 侧：校验 → 用证据回填 `citation/url` → 生成 `lead / mechanism_card / conclusion / inline_poll / editorial` → 写库。**模型不写 block payload，不写引用文本。**

### 5.3 五条硬规则

1. 引用只能来自本次 run 的证据表，服务端回填。
2. ≥2 个来源，且至少 1 个非 `zhihu.com` 域名；做不到就降级 `grade`，不许硬凑。
3. 卡片 `grade` 必须 ≥ 所有 `conclusion.grade`。
4. Reviewer 用不同模型或不同提示，只读证据原文。
5. 每张卡保存 `run_id / prompt_version / evidence_ids / content_hash`。

### 5.4 审核模式

- `REVIEW_SAMPLE_RATE=0.2`：通过 QC 的卡按 hash 抽 20% 进人工队列，其余直接 approved。
- 抽中的卡在人工处理前保持 `pending_review`，不阻塞其余卡入池；池不足时优先用已 approved 的复用卡补。
- 连续 30 天无人工驳回后可将抽样率降到 0.05。

---

## 6. 数据模型与迁移

### 6.1 新增表

```sql
CREATE TABLE generation_runs (
  id BIGSERIAL PRIMARY KEY,
  biz_date DATE NOT NULL UNIQUE,          -- 目标发布日
  status TEXT NOT NULL,                   -- running|succeeded|degraded|failed
  stage TEXT NOT NULL,
  target_count INT NOT NULL,
  produced_count INT NOT NULL DEFAULT 0,
  passed_count INT NOT NULL DEFAULT 0,
  pooled_count INT NOT NULL DEFAULT 0,
  recycled_count INT NOT NULL DEFAULT 0,
  quota_used JSONB,
  model TEXT, prompt_version TEXT,
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at TIMESTAMPTZ,
  error TEXT
);

CREATE TABLE evidence_items (
  id BIGSERIAL PRIMARY KEY,
  run_id BIGINT REFERENCES generation_runs(id),
  provider TEXT NOT NULL,                 -- hot|zhihu_search|global_search|question_answers
  query TEXT, url TEXT NOT NULL, title TEXT, author TEXT,
  content_text TEXT, raw JSONB,
  content_hash TEXT NOT NULL UNIQUE,
  fetched_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE topic_candidates (
  id BIGSERIAL PRIMARY KEY,
  run_id BIGINT REFERENCES generation_runs(id),
  question TEXT NOT NULL, normalized TEXT NOT NULL,
  evidence_ids JSONB NOT NULL,
  grade_hint TEXT, discipline TEXT,
  status TEXT NOT NULL,                   -- candidate|selected|drafted|rejected
  reject_reason TEXT,
  UNIQUE (run_id, normalized)
);

CREATE TABLE card_evidence (
  card_id BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  evidence_id BIGINT NOT NULL REFERENCES evidence_items(id),
  PRIMARY KEY (card_id, evidence_id)
);
```

### 6.2 cards 扩展

```sql
ALTER TABLE cards ADD COLUMN origin TEXT NOT NULL DEFAULT 'manual'; -- seed|agent|manual
ALTER TABLE cards ADD COLUMN run_id BIGINT REFERENCES generation_runs(id);
ALTER TABLE cards ADD COLUMN content_hash TEXT;
CREATE UNIQUE INDEX uk_cards_content_hash ON cards(content_hash) WHERE content_hash IS NOT NULL;
CREATE INDEX idx_cards_published_at ON cards(published_at);

-- 发号：从现有最大卡号之后开始，避开种子 042–115
CREATE SEQUENCE card_no_seq;
SELECT setval('card_no_seq', COALESCE((SELECT MAX(card_no) FROM cards), 0) + 1, false);
```

> `SeedCard` 的 `verified_at` 目前硬编码 `DATE '2026-12-02'`，生成卡必须新增带日期的插入端口，不能复用它。

### 6.3 复用迁移（D2）

```sql
-- 注意：schema 每次启动都会执行，必须同时从 schema 常量里删掉旧索引，
-- 否则迁移删掉后下次启动又被建回来。
DROP INDEX IF EXISTS uk_daily_pool_card;
CREATE UNIQUE INDEX IF NOT EXISTS uk_daily_pool_date_card ON daily_pool(biz_date, card_id);
CREATE INDEX IF NOT EXISTS idx_daily_pool_card_date ON daily_pool(card_id, biz_date DESC);
```

- SQLite 是内存库、每次重建，只改 schema 常量即可。
- PG 走 `schema_migrations` 新版本（如 `20261207_pool_reuse`）。
- 复用候选查询：

```sql
SELECT c.id FROM cards c
WHERE c.status = 'published'
  AND NOT EXISTS (
    SELECT 1 FROM daily_pool p
     WHERE p.card_id = c.id AND p.biz_date > $1::date - $2::int
  )
ORDER BY random() LIMIT $3;
```

### 6.4 未来发布

新增端口 `PublishPoolAt(ctx, bizDate, at)`：

```sql
UPDATE cards SET status='published',
       published_at = COALESCE(published_at, $at)
 WHERE status='scheduled'
   AND id IN (SELECT card_id FROM daily_pool WHERE biz_date=$1::date);
```

- 新鲜卡：`published_at` 写成 D+1 00:00，00:00 前 `/cards` 不可见。
- 复用卡：保持 `published`，不参与 scheduled 流程；`published_at` 仍是旧值，立即对卡片库可见（本来就存在）。

### 6.5 读侧过滤

```sql
-- PublishedCards / GradeFacets
AND (published_at IS NULL OR published_at <= now())
```

`/today` 不需要改：`DailyPool` 已按 `biz_date` 限定。`canRead` 对未抽到的池内卡返回 40302，正文不会提前泄露。

### 6.6 端口与事务

建议在 `store` 包新增独立端口（不塞进 `Repo`，避免 API 依赖生产逻辑）：

```go
type CuratorRepo interface {
    StartRun / FinishRun / GetRun
    InsertEvidence / EvidenceByIDs
    NextCardNo
    InsertGeneratedCard   // cards + blocks + sources，单事务
    ReplaceDailyPool      // 单事务：写池 + 新鲜卡置 scheduled
    PublishPoolAt
    RecycleCandidates
    TryAdvisoryLock       // 或单独锁端口
}
```

`ReplaceDailyPool` 必须整批事务，替代现在逐条 `PutPoolEntry` 的写法（后者把唯一冲突统一报成 `ErrDuplicatePoolSeq`，重跑时无法区分是 seq 冲突还是卡已入池）。

---

## 7. 实施计划

总工期约 **7~9 人日** + 30 天连跑观察。每个里程碑都可独立验收、独立上线。

### M0 · 基座与发布语义（1 人日）

| # | 任务 | 文件 |
|---|---|---|
| M0-1 | `daily_pool` 索引迁移 + schema 同步 | `store/postgres/repo.go`、`store/sqlite/repo.go` |
| M0-2 | `PublishPoolAt` + `ReplaceDailyPool` | 两个适配器 + 测试 |
| M0-3 | `/cards`、`GradeFacets` 的 `published_at` 过滤 | `repo_impl.go` + 接口测试 |
| M0-4 | 卡号 sequence + `NextCardNo` | 迁移 + 两个适配器 |
| M0-5 | `generation_runs` / `evidence_items` / `topic_candidates` / `card_evidence` 建表 | 迁移 + 两个适配器 |
| M0-6 | 生产 `SEED=false`；启动日志提示 | `cmd/api/main.go` |

**验收**：手工插入 20 张卡 → `ReplaceDailyPool(D+1)` → `PublishPoolAt(D+1, 次日 00:00)`；D 日 `/today` 不变，D+1 零点后生效；`/cards` 在零点前查不到新卡。

### M1 · 采集与证据（1.5 人日）

| # | 任务 | 说明 |
|---|---|---|
| M1-1 | `zhihucli` 适配器 | `exec.CommandContext`，30s 超时，解析 `Code/Message/Data`；`hot` / `search zhihu` / `search global` / `question answers` / `quota` |
| M1-2 | 二进制路径与凭据 | 固定绝对路径 + SHA 校验；`ZHIHU_ACCESS_SECRET` 注入，不走 PATH |
| M1-3 | 原始响应归档 | `data/runs/<biz_date>/*.json`，供回放与审计 |
| M1-4 | 配额守卫 | 读 `RemainingQuota`，`预算 = floor(剩余 × 0.7 / 单卡调用数)` |
| M1-5 | fake CLI | `testdata` 回放真实响应，单测不烧配额 |

**验收**：一条命令产出 ≥100 条证据、去重后 ≥25 个候选议题，原始 JSON 可回放。

### M2 · Agent 写作与入库（2 人日）

| # | 任务 | 说明 |
|---|---|---|
| M2-1 | `llm.Client`（OpenAI 兼容） | `net/http`，无 SDK；超时/重试/用量统计 |
| M2-2 | Planner 提示词 | 选题 + 学科/分级建议，输出 JSON |
| M2-3 | Writer 提示词 + schema | 20 张卡并发 3~5；JSON 严格校验 |
| M2-4 | 服务端回填 | `sourceIds` → citation/url；生成 block；`verifier='卡思'` |
| M2-5 | 幂等入库 | `content_hash` 唯一；单卡事务；重跑不重复 |
| M2-6 | prompt 版本化 | `prompts/v1/*.md`，run 记录 `prompt_version` |

**验收**：同一份证据重跑两次，卡片数量与内容 hash 完全一致；无重复卡。

### M3 · QC、编排与发布（1.5 人日）

| # | 任务 | 说明 |
|---|---|---|
| M3-1 | 规则校验器 | 12 项（来源、域名、分级、篇幅、投票、去重、敏感词、HTML 清洗） |
| M3-2 | Reviewer Agent | 独立提示/模型，输出问题清单 |
| M3-3 | 抽检队列 | `REVIEW_SAMPLE_RATE`，`pending_review` 不阻塞 |
| M3-4 | 池编排 | 新鲜 20 + 复用补缺（≤6，冷却 45 天）；< `POOL_MIN` 不发布 |
| M3-5 | 发布与撤稿 | `PublishPoolAt`、`withdraw --biz-date`、`withdraw --card-no` |
| M3-6 | 失败降级 | 复用 → 沿用上一期 → 告警 |

**验收**：连续 3 天自动产出；人为把第 3 天配额置 0，系统用复用卡补齐且不发空池。

### M4 · 调度与运维（1 人日）

| # | 任务 | 说明 |
|---|---|---|
| M4-1 | `curator` 子命令 | `run / status / approve / withdraw / replay` |
| M4-2 | 单实例锁 | `pg_try_advisory_lock(hashtext('curator:'||biz_date))` |
| M4-3 | 外部 cron | 21:00 Asia/Shanghai；容器 `TZ` 显式设置 |
| M4-4 | 告警 | 23:30 池 < 10、run failed、配额 < 20%、发布失败 |
| M4-5 | runbook | 手动补跑、回滚、换密钥、升级 CLI |

**验收**：kill 进程后重跑同一日期不产生重复卡；重复触发第二个进程秒退。

### M5 · 30 天连跑（运营期）

- 每天 21:00 自动跑，23:30 自动巡检。
- 第 1 周每天人工看 20 张，第 2 周起按 20% 抽检。
- 验收：**连续 30 天 20/20 不断更**，`caught_up` 比例、抽空率、次日回访达标。

---

## 8. 测试计划

| 层 | 用例 |
|---|---|
| 单元 | 索引迁移幂等、`ReplaceDailyPool` 事务、`PublishPoolAt` 幂等、复用冷却、配额预算、JSON 校验、去重 |
| 集成（SQLite + fake CLI + fake LLM） | 完整 run；重跑不重复；配额 0 → 复用 → 沿用上一期；单卡失败隔离 |
| 时间语义 | `FIXED_NOW` 下 curator 拒绝执行；D 日看不到 D+1 卡；D+1 零点可见；`published_at` 未来时 `/cards` 不可见 |
| 回归 | `go test ./...`、`npm test`、`e2e_smoke.sh`（扩到 10 抽、已读不再发、跨日新池） |
| 回放 | 用归档证据跑 30 天，不消耗配额；对比卡数、分级分布、来源域名分布 |

---

## 9. 运维手册（上线后）

```bash
# 手动跑某天（默认 D+1）
curator run --target-date 2026-12-08

# 查看状态
curator status --target-date 2026-12-08

# 只重跑某一阶段
curator run --target-date 2026-12-08 --from qc

# 撤回整期
curator withdraw --biz-date 2026-12-08

# 撤回单卡
curator withdraw --card-no 131
```

- **发布失败**：池已写入但状态未变；重跑 `--from publish`，不会重复写卡。
- **卡片有事实错误**：先 `withdraw --card-no`，池自动缩小，用户端不会 500；再决定是否补卡。
- **整期不可用**：`withdraw --biz-date`，`DailyPool` 自动回退到上一期，不会 `not_ready`。
- **密钥轮换**：更新 secret → `curator run --dry-run` 验证 → 次日正常跑。

---

## 10. 风险与遗留

| 风险 | 现状 | 处理 |
|---|---|---|
| 配额波动 | D1 已确认够用 | 预算守卫 + 复用兜底，不做日常降级 |
| 复用对老用户无效 | 阅读历史永久排除 | 接受；新鲜卡下限 10 保证满勤。若产品要「老卡重现」，P3 改 `DealDraw` 排除规则（按 `opened_at` 冷却） |
| 模型幻觉引用 | 已用 `sourceIds` + 服务端回填封死 | Reviewer 复核 + 抽检 |
| 抽检漏网 | 20% 抽样 | 首月全量人工看，稳定后降抽样率 |
| 版权与署名 | 卡片为蒸馏改写 | 保留作者与原文链接；不整段搬运 |
| 提示注入 | 知乎正文是不可信数据 | Writer 只读结构化摘录；工具白名单；不执行正文指令 |
| 图文质量 | D5 默认文字卡面 | 后续可接程序化 SVG 封面，不阻塞上线 |
| 云端定时能力不确定 | 未确认 CloudBase 是否支持长任务 | 默认跑在 104 宿主机 cron；CloudBase 只做 API |

---

## 11. 文件清单

新增：

```
server/cmd/curator/main.go
server/internal/curator/{run,collect,plan,write,qc,ingest,pool,publish}.go
server/internal/curator/prompts/v1/*.md
server/internal/curator/testdata/            # fake CLI 响应、回放样本
server/internal/llm/client.go
server/internal/zhihucli/client.go
server/internal/store/curator_repo.go        # 端口
deploy/curator.cron
```

修改：

```
server/internal/store/postgres/repo.go          # 表、索引、迁移、published_at 过滤
server/internal/store/postgres/repo_impl.go     # ReplaceDailyPool / PublishPoolAt
server/internal/store/sqlite/repo.go            # 同步 schema
server/internal/store/sqlite/repo_impl.go       # 同步实现
server/internal/store/store.go                  # 如选独立端口则不改 Repo
server/cmd/api/main.go                          # 生产 SEED=false
scripts/e2e_smoke.sh                            # 10 抽 + 已读排除 + 跨日新池
README.md                                       # 新环境变量与运维命令
```

---

## 与预置插画卡的内容差距（2026-12-06 对照 #10）

基线：`origin/main@07638ee`，默认预置内容为 15 张插画卡（NO.101–115）。
对照对象：本次 Agent 生产的 `NO.046`（真实知乎证据 + 会话写作）。

### 结构差异

| 维度 | 预置插画卡 NO.101 | 生成卡 NO.046 |
|---|---|---|
| 块序列 | editorial → 阅读前投票 → illustration×3 → conclusion → 反思投票（7 块） | lead → mechanism_card → conclusion×3 → inline_poll（6 块） |
| 卡面 | 全幅封面 + 短标题（两行）+ 刊头/期号 | 无 editorial，走 `editorial-face-plain` 文字卡面 |
| 分镜 | 3 张插图，每张 60 字左右（场景 → 机制 → 边界） | 0 张 |
| 阅读前投票 | 有，题干=卡片标题 | 有（渲染在最前），但题干是独立问句 |
| 反思投票 | 有（position=end） | 无 |
| 结论 | 1 条，等于 summary | 3 条分级结论，阅读页会渲染成 3 个「带走一个新发现」 |
| 来源 | 2–3 条，含知乎问答/专栏 | 3 条，全部知乎 |
| 元数据 | category、issue、imageNote、看山 IP | discipline/subTopic，无 issue/imageNote |

### 量化对比

| 指标 | 插画卡均值 | 生成卡 |
|---|---|---|
| 标题字数 | 16.5 | 15 |
| 摘要字数 | 25.8 | 49 |
| 钩子/导语 | 29.1（hook） | 68（lead） |
| 分镜正文 | 63.3 × 3 ≈ 190 | 无 |
| 机制展示 | 藏在分镜里 | mechanism_card 一段 89 字 |
| 互动题 | 2 道 | 1 道 |
| 封面/插图 | 1 + 3 张 | 0 |

### 结论

差距是**结构性的**，不是文案润色能补：

1. 生成卡缺 `editorial`（封面/短标题/刊头/期号/钩子/图注），而 `EditorialFrom` 要求 `cover` 非空，所以即使补上短标题也不会展示。
2. 阅读页的「看山的三步故事」是 `illustration` 块驱动的；没有图就没有漫画叙事。
3. 预置卡是 2 题闭环（读前猜、读后再想），生成卡只有 1 题。
4. 生成卡正文量并不少，但形态是「词条 + 分级结论」，不是「场景故事」。

### 对齐路径

| 方案 | 改动 | 能补上的差距 |
|---|---|---|
| A. 只对齐文本骨架 | 契约加 hook/shortTitle/3 段分镜文本/反思题；QC 加规则 | 文案与互动接近，卡面仍无图 |
| B. 程序化封面 | 按标题/学科生成确定性 SVG 封面，写入 editorial.cover | 卡面接近；阅读页仍无 3 张分镜图 |
| C. 完整对齐 | 每卡 1 封面 + 3 分镜图，接图像模型与风格审核 | 与 NO.101–115 同质 |
| D. 双形态 | 明确 agent 卡是纯文字版式，前端区分 | 不假装同质，但产品要有两种读法 |

### 集成风险

- #10 启动时会 `PruneLegacyPreset(39,61)`。生成卡号若从空库开始（MAX+1）可能落入 39–61 被误删；生产有 101–115 兜底时从 116 起，安全。建议生成卡号从 1000 起，或把清理区间与 `origin` 绑定。
- #10 的 `handlers.go` 也补了 `dailyLimit/availableCount`，合并时以同一份实现为准。
