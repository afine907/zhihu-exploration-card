#!/usr/bin/env bash
# 全量验收：接口层 + 视觉还原 + 移动端旅程 + 桌面端旅程
#
# 用法：
#   1) 起交互稿静态服务（视觉比对基准）
#      python -m http.server 8899 --bind 127.0.0.1 \
#        --directory docs/design-reference
#   2) 起实现服务
#      cd server && go run ./cmd/api -addr 127.0.0.1:8805 -storage sqlite -web ../web/dist
#   3) bash scripts/verify_all.sh http://127.0.0.1:8805 http://127.0.0.1:8899
set -uo pipefail

IMPL="${1:-http://127.0.0.1:8805}"
REF="${2:-http://127.0.0.1:8899}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FAILED=0

section() { printf '\n\033[1m========== %s ==========\033[0m\n' "$1"; }

section "1/5 后端单元与集成测试"
( cd "$ROOT/server" && go test ./... -count=1 2>&1 | grep -E 'ok |FAIL' ) || FAILED=1

section "2/5 前端单元与组件测试"
( cd "$ROOT/web" && npx vitest run 2>&1 | grep -E 'Tests |FAIL' ) || FAILED=1

section "3/5 接口层联调（24 项断言）"
bash "$ROOT/scripts/e2e_smoke.sh" "$IMPL" 2>&1 | tail -4 || FAILED=1

section "4/5 视觉还原比对（几何与样式）"
( cd "$ROOT/web" && node scripts/visual_parity.mjs "$REF" "$IMPL" 2>&1 | tail -4 ) || FAILED=1

section "5/5 用户交互旅程（移动端 + 桌面端）"
( cd "$ROOT/web" && node scripts/journey_e2e.mjs "$IMPL" 2>&1 | tail -4 ) || FAILED=1
( cd "$ROOT/web" && node scripts/journey_desktop.mjs "$IMPL" 2>&1 | tail -4 ) || FAILED=1

printf '\n\033[1m================================\033[0m\n'
if [ "$FAILED" -eq 0 ]; then
  printf '\033[32m全部验收通过\033[0m\n'
else
  printf '\033[31m存在失败项，请查看上方输出\033[0m\n'
fi
printf '\033[1m================================\033[0m\n'
exit "$FAILED"
