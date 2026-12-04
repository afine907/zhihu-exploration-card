# 探索卡 / Exploration Card — 实现说明

> 说明：本文写于整理目录之前，记录的是当时的实现与验收结论；代码结构已调整为仓库根目录下的 `server/` 与 `web/`，路径以根目录 README 为准。

技术方案见同目录的 `tech-design.md`（v0.3）。

> v0.3 变更：每日 20 张、00:00 日切；今日页移除动效开关/跳过/状态条，移动端改为一屏布局；
> 阅读页改为 Motion 驱动的全屏 Overlay；新增 `motion@15` 统一页面与抽卡过渡。
> 本文其余数字（测试数、视觉断言数）为首版记录，最新值见 `implementation-report.md` 第 0 节。

## 目录

```
（仓库根目录）/├── server/                  Go 1.22 + Gin 后端
│   ├── cmd/api/             入口（-addr / -fixed-now / -seed / -web）
│   ├── internal/domain/     实体、枚举、领域错误
│   ├── internal/store/      Repo 端口 + SQLite 适配器（含 DDL、事务、唯一约束）
│   ├── internal/service/    today（连抽）/ card（正文·投票·收藏·进度）/ trajectory
│   ├── internal/transport/  Gin 路由、中间件、处理器、错误码映射
│   └── internal/seed/       演示内容（取自交互稿字面值）
├── web/                     React 18 + TS + Vite + Tailwind 前端
│   ├── tailwind.config.js   设计令牌（直接移植交互稿内联 config）
│   ├── src/styles.css       纸质卡牌质感、3D 翻转、四向展开（逐值复制稿内 <style>）
│   ├── src/api/             类型契约 + HTTP 客户端
│   ├── src/features/today/  抽卡状态机、reduced-motion
│   ├── src/components/      外壳/导航/卡片/徽章/卡组条/分级图例
│   ├── src/pages/           今日 / 阅读 / 卡片库 / 轨迹 / 我的
│   └── scripts/visual_parity.mjs  视觉还原比对（几何与样式断言，v0.3 为 22 项）
└── scripts/e2e_smoke.sh     前后端联调验收（24 项断言，可重复执行）
```

## 运行

```bash
# 后端（默认 127.0.0.1:8787，装载 20 张今日池 + 3 张历史卡）
cd server && go run ./cmd/api

# 后端同时托管前端产物（单端口同源联调）
cd web && npm install && npm run build
cd ../server && go run ./cmd/api -addr 127.0.0.1:8788 \
  -fixed-now "2026-12-04T10:00:00+08:00" -web "../web/dist"

# 前端开发模式（Vite 代理 /api 到 8787）
cd web && npm run dev
```

## 测试

```bash
cd server && go test ./... -count=1          # 44 用例
cd web && npx vitest run                     # 24 用例
cd web && npm run typecheck                  # tsc --noEmit
bash scripts/e2e_smoke.sh http://127.0.0.1:8788   # 联调断言（含 20 抽 + 抽空 40904）

# 视觉还原比对（需同时起交互稿服务与实现服务）
python -m http.server 8899 --bind 127.0.0.1   --directory docs/design-reference
cd web && node scripts/visual_parity.mjs http://127.0.0.1:8899 http://127.0.0.1:8788
```

## 存储适配器说明

当前使用**纯 Go SQLite（内存库）**，原因是本机 Docker 守护进程未运行、无 PostgreSQL 与 Redis 客户端。
选择理由：SQLite 提供真实的 SQL 语义 —— 唯一约束、`ON CONFLICT`、事务、并发写锁都会真实生效，
因此 `uk_draw_user_card` 驱动的并发发牌重试、`MergeGuestInto` 的五表事务、进度 `MAX()` 单调性
都不是 mock，而是被真实数据库验证过的。

生产切 PostgreSQL 只需实现同一 `store.Repo` 接口（`internal/store/postgres`），
服务层与传输层零改动。幂等表现在是进程内 map（`service/today/idem.go`），多实例部署时替换为 Redis 即可，
接口语义已按 `SETNX` + 回放设计。
