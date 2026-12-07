#!/usr/bin/env bash
# 前后端联调验收脚本（可重复执行）。
# 用法：先启动后端（见 README），再执行本脚本。
#   bash scripts/e2e_smoke.sh http://127.0.0.1:8788
set -uo pipefail

BASE="${1:-http://127.0.0.1:8788}"
API="$BASE/api/v1"
JAR="$(mktemp)"
RUN_ID="e2e-$(date +%s)-$$"   # 唯一设备标识，保证脚本可重复执行
PASS=0
FAIL=0

ok()   { PASS=$((PASS+1)); printf '  \033[32m✓\033[0m %s\n' "$1"; }
bad()  { FAIL=$((FAIL+1)); printf '  \033[31m✗\033[0m %s\n' "$1"; }
check() { if [ "$2" = "$3" ]; then ok "$1 ($2)"; else bad "$1: 期望 $3，实际 $2"; fi; }

jqf() { python -c "import json,sys;d=json.load(sys.stdin);print(eval('d'+sys.argv[1]))" "$1" 2>/dev/null; }

# 后端在 APP_ENV=production 下强制同源校验：未配置 ALLOWED_ORIGINS 时一律拒绝写请求
# （防「忘配 = 不校验」）。浏览器会自动发 Origin，curl 不会 —— 非浏览器验收必须显式补上，
# 否则线上环境会拿到 403/40301。默认用被测地址自身作为 Origin。
ORIGIN="${ORIGIN:-$BASE}"

code_of() { curl -s -o /dev/null -w '%{http_code}' -H "Origin: $ORIGIN" "$@"; }

echo "== 0. 健康检查 =="
check "healthz" "$(code_of "$BASE/healthz")" "200"
check "index.html 可访问" "$(code_of "$BASE/")" "200"

echo "== 1. 未登录访问受保护接口 =="
check "GET /today 无会话" "$(code_of "$API/today")" "401"
check "会话探测返回 200（BUG-4）" "$(code_of "$API/auth/session")" "200"

echo "== 2. 游客登录 =="
check "POST /auth/guest" "$(code_of -c "$JAR" -X POST "$API/auth/guest" \
  -H 'Content-Type: application/json' -d "{\"deviceId\":\"$RUN_ID\"}")" "200"

echo "== 3. 今日页初始态 =="
TODAY=$(curl -s -b "$JAR" "$API/today")
check "drawState" "$(echo "$TODAY" | jqf "['data']['drawState']")" "fresh"
check "cardBack 不泄露卡号" "$(echo "$TODAY" | jqf "['data']['cardBack']['cardNoLabel']")" "NO. ???"
POOL=$(echo "$TODAY" | jqf "['data']['poolSize']")
LIMIT=$(echo "$TODAY" | jqf "['data']['dailyLimit']")
AVAILABLE=$(echo "$TODAY" | jqf "['data']['remaining']")
check "每日抽卡上限" "$LIMIT" "10"
echo "  poolSize = $POOL，当前可抽 $AVAILABLE 张"

echo "== 4. 游客免费抽 3 张 =="
LIMIT_GUEST=$(echo "$TODAY" | jqf "['data']['guestDrawLimit']")
check "游客免费额度" "$LIMIT_GUEST" "3"
TRIES=$AVAILABLE
if [ "$TRIES" -gt "$LIMIT_GUEST" ]; then TRIES=$LIMIT_GUEST; fi
i=1
while [ "$i" -le "$TRIES" ]; do
  R=$(curl -s -b "$JAR" -H "Origin: $ORIGIN" -X POST "$API/today/draw" \
    -H 'Content-Type: application/json' -H "Idempotency-Key: e2e-$i" -d '{"client":"h5"}')
  STATE=$(echo "$R" | jqf "['data']['drawState']")
  REMAIN=$(echo "$R" | jqf "['data']['remaining']")
  NO=$(echo "$R" | jqf "['data']['justDrawn']['cardNoLabel']")
  if [ "$i" -eq 1 ]; then FIRST_NO=$(echo "$R" | jqf "['data']['justDrawn']['cardNo']"); fi
  check "第 $i 抽 $NO 后剩余" "$REMAIN" "$((AVAILABLE-i))"
  i=$((i+1))
done
check "游客抽满后状态" "$STATE" "exhausted"

echo "== 5. 游客第 4 张：引导登录而非错误 =="
LAST=$(curl -s -b "$JAR" -H "Origin: $ORIGIN" -X POST "$API/today/draw" -H 'Content-Type: application/json' \
  -H "Idempotency-Key: e2e-over" -d '{}')
# 池子不足 3 张时先撞池空；正常 20 张池则撞游客额度。两种都不是 5xx。
EXPECTED=40304
if [ "$AVAILABLE" -lt "$LIMIT_GUEST" ]; then EXPECTED=40904; fi
check "游客额度用完后返回业务码" "$(echo "$LAST" | jqf "['code']")" "$EXPECTED"
if [ "$EXPECTED" = "40304" ]; then
  check "览图自述需要登录" "$(curl -s -b "$JAR" "$API/today" | jqf "['data']['reason']")" "login_required"
fi

echo "== 6. 幂等重放（用独立会话，避免与「已抽空」状态混淆）=="
JAR2="$(mktemp)"
curl -s -c "$JAR2" -H "Origin: $ORIGIN" -X POST "$API/auth/guest" -H 'Content-Type: application/json' \
  -d "{\"deviceId\":\"$RUN_ID-idem\"}" >/dev/null
K="e2e-idem-$$"
A=$(curl -s -b "$JAR2" -H "Origin: $ORIGIN" -X POST "$API/today/draw" -H 'Content-Type: application/json' -H "Idempotency-Key: $K" -d '{}')
B=$(curl -s -b "$JAR2" -H "Origin: $ORIGIN" -X POST "$API/today/draw" -H 'Content-Type: application/json' -H "Idempotency-Key: $K" -d '{}')
check "重放标记" "$(echo "$B" | jqf "['data']['idempotentReplay']")" "True"
check "重放不多扣卡" "$(echo "$B" | jqf "['data']['drawnCount']")" "1"
# 首抽响应刻意不带该字段（仅重放时下发），空值即为正确
FIRST_REPLAY=$(echo "$A" | jqf "['data']['idempotentReplay']")
if [ -z "$FIRST_REPLAY" ]; then ok "首抽不带重放标记"; else bad "首抽不应有重放标记，实际 $FIRST_REPLAY"; fi
rm -f "$JAR2"

echo "== 7. 越权与参数校验 =="
check "不存在的卡(404)" "$(code_of -b "$JAR" "$API/cards/999")" "404"
check "非法卡号(400)" "$(code_of -b "$JAR" "$API/cards/abc")" "400"
check "缺幂等键(400)" "$(code_of -b "$JAR" -X POST "$API/today/draw" \
  -H 'Content-Type: application/json' -d '{}')" "400"

echo "== 8. 卡片库与轨迹 =="
LIB=$(curl -s -b "$JAR" "$API/cards?limit=5")
HASMORE=$(echo "$LIB" | jqf "['data']['hasMore']")
ITEMS=$(echo "$LIB" | python -c "import json,sys;print(len(json.load(sys.stdin)['data']['items']))")
if [ "$ITEMS" -gt 0 ]; then ok "卡片库返回 $ITEMS 条"; else bad "卡片库为空"; fi
check "游标分页标记" "$HASMORE" "True"

TRAJ=$(curl -s -b "$JAR" "$API/trajectory")
check "只抽卡时轨迹为空" "$(echo "$TRAJ" | jqf "['data']['stats']['cardsRead']")" "0"

echo "== 9. 阅读后入轨迹，进度同步 =="
check "打开正文" "$(code_of -b "$JAR" -X POST "$API/cards/$FIRST_NO/read" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: e2e-open' -d '{}')" "200"
check "打开即计入阅读历史" "$(curl -s -b "$JAR" "$API/trajectory" | jqf "['data']['stats']['cardsRead']")" "1"
curl -s -b "$JAR" -H "Origin: $ORIGIN" -X PUT "$API/cards/$FIRST_NO/progress" -H 'Content-Type: application/json' \
  -H "Idempotency-Key: e2e-prog" -d '{"maxPct":92,"dwellMs":45000}' >/dev/null
check "轨迹同步阅读进度" "$(curl -s -b "$JAR" "$API/trajectory" | jqf "['data']['timeline'][0]['maxPct']")" "92"

echo
echo "================================"
printf '通过 %d，失败 %d\n' "$PASS" "$FAIL"
echo "================================"
rm -f "$JAR"
[ "$FAIL" -eq 0 ]
