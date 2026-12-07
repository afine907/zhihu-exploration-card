#!/usr/bin/env bash
# 登录后用户旅程验收（真实知乎账号 + 真实数据，只读）。
#
# 背景：scripts/e2e_smoke.sh 全程是游客旅程，知乎登录后的页面
#（/me/profile、关注的人、创作列表、分页）没有端到端覆盖，只有前端
# mock 组件测试。OAuth 授权本身必须真人点浏览器，无法自动化；但授权完成后
# 的旅程可以用「库里已有的有效会话」只读地跑一遍。
#
# 用法：
#   bash scripts/e2e_zhihu_journey.sh [BASE_URL]
#   DATABASE_URL='postgres://...' bash scripts/e2e_zhihu_journey.sh https://...
#
# 未传 DATABASE_URL 时，从 CloudBase 云托管服务的环境变量里取（需要已 tcb 登录）。
# 只做 GET，不建会话、不写库、不退出登录；结束不改动任何数据。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE="${1:-https://zhihu-exploration-card-360818-10-1550628308.sh.run.tcloudbase.com}"
ENV_ID=flying-locust-d6gfrebk282e111e0
SVC=zhihu-exploration-card

PASS=0
FAIL=0
ok()  { PASS=$((PASS + 1)); printf '  \033[32m✓\033[0m %s\n' "$*"; }
bad() { FAIL=$((FAIL + 1)); printf '  \033[31m✗\033[0m %s\n' "$*"; }
section() { printf '\n\033[1m== %s ==\033[0m\n' "$*"; }

have() { command -v "$1" >/dev/null 2>&1; }
have curl || { echo "缺少 curl"; exit 2; }
have python || have python3 || { echo "缺少 python"; exit 2; }
PY=$(command -v python || command -v python3)
have docker || { echo "缺少 docker（用于只读查询数据库里的有效会话）"; exit 2; }

# ---------- 取 DSN（不打印） ----------
if [ -z "${DATABASE_URL:-}" ]; then
  G="$(npm root -g)"
  CLI="$G/@cloudbase/cli/bin/tcb"
  [ -f "$CLI" ] || { echo "未设置 DATABASE_URL，且找不到 CloudBase CLI"; exit 2; }
  DATABASE_URL=$(node "$CLI" cloudrun detail -e "$ENV_ID" -s "$SVC" 2>/dev/null | "$PY" -c '
import sys, json
t = sys.stdin.read()
d = json.loads(t[t.find("{"):])
print(json.loads(d["ServerConfig"]["EnvParams"])["DATABASE_URL"])
')
fi
[ -n "${DATABASE_URL:-}" ] || { echo "没有数据库连接串"; exit 2; }

psql_q() {
  # Neon 免费版会休眠，首个连接常被拒（connection refused / SSL EOF），重试即可。
  local attempt out
  for attempt in 1 2 3 4; do
    out=$(docker run --rm -e PGPASSWORD -e PGSSLMODE=require postgres:16-alpine \
      psql "$DATABASE_URL" -tA -F'|' -c "$1" 2>&1)
    case "$out" in
      *"Connection refused"*|*"SSL SYSCALL error"*|*"could not connect"*|*"starting up"*)
        sleep 2; continue ;;
    esac
    printf '%s\n' "$out"
    return 0
  done
  printf '%s\n' "$out"
}

# ---------- 找一个已绑定知乎且有未过期会话的用户 ----------
section "0. 准备：从库里取一个已登录的知乎用户（只读）"
ROW=$(psql_q "SELECT s.id, s.user_id, coalesce(z.fullname,''), coalesce(z.uid,'')
              FROM sessions s JOIN zhihu_accounts z ON z.user_id = s.user_id
              WHERE s.expires_at > now()
              ORDER BY s.created_at DESC LIMIT 1;")
SID="${ROW%%|*}"
REST="${ROW#*|}"
UID_APP="${REST%%|*}"
REST="${REST#*|}"
FULLNAME="${REST%%|*}"
ZH_UID="${REST#*|}"

if [ -z "$SID" ]; then
  bad "没有可用的知乎登录会话（先在浏览器登录一次再跑）"
  printf '\n通过 %d，失败 %d\n' "$PASS" "$FAIL"
  exit 1
fi
ok "会话用户：${FULLNAME:-（空昵称）}（app user_id=$UID_APP，zhihu uid=${ZH_UID:0:6}…）"

BODY=""
HTTP_CODE=""
call() { # call <path>：结果写进 BODY / HTTP_CODE（不能放进 $( )，否则变量丢在子 shell 里）
  local out
  out=$(curl -s --max-time 25 -w '\n__HTTP__%{http_code}' -b "ec_sess=$SID" -H 'Accept: application/json' "$BASE$1")
  HTTP_CODE="${out##*__HTTP__}"
  BODY="${out%__HTTP__*}"
}

jget() { printf '%s' "$1" | "$PY" -c 'import sys,json;d=json.load(sys.stdin);print(eval(sys.argv[1]))' "$2" 2>/dev/null; }

section "1. 会话识别（/me）"
call /api/v1/me
[ "$HTTP_CODE" = 200 ] && ok "/me 200" || bad "/me HTTP $HTTP_CODE"
[ "$(jget "$BODY" 'd["code"]')" = 0 ] && ok "code=0" || bad "code=$(jget "$BODY" 'd["code"]')"
[ "$(jget "$BODY" 'd["data"]["zhihuLinked"]')" = True ] && ok "zhihuLinked=true" || bad "zhihuLinked=$(jget "$BODY" 'd["data"]["zhihuLinked"]')"
NICK=$(jget "$BODY" 'd["data"].get("nickname","")')
[ -n "$NICK" ] && ok "昵称：$NICK" || bad "昵称为空"

section "2. 用户页资料（/me/profile）"
call /api/v1/me/profile
[ "$(jget "$BODY" 'd["code"]')" = 0 ] && ok "code=0" || bad "code=$(jget "$BODY" 'd["code"]')"
[ "$(jget "$BODY" 'd["data"]["linked"]')" = True ] && ok "linked=true" || bad "linked=$(jget "$BODY" 'd["data"]["linked"]')"
P_UID=$(jget "$BODY" 'd["data"]["profile"]["uid"]')
[ -n "$P_UID" ] && ok "profile.uid 存在（${P_UID:0:6}…）" || bad "profile.uid 为空"
P_NAME=$(jget "$BODY" 'd["data"]["profile"]["fullname"]')
[ -n "$P_NAME" ] && ok "profile.fullname：$P_NAME" || bad "profile.fullname 为空"

section "3. 关注的人（分页）"
call '/api/v1/zhihu/followees?limit=5'
[ "$HTTP_CODE" = 200 ] && ok "/zhihu/followees 200" || bad "/zhihu/followees HTTP $HTTP_CODE code=$(jget "$BODY" 'd["code"]')"
N=$(jget "$BODY" 'len(d["data"]["items"])')
ok "首页拿到 $N 条关注"
END=$(jget "$BODY" 'd["data"]["paging"]["isEnd"]')
NEXT=$(jget "$BODY" 'd["data"]["paging"].get("nextOffset","")')
if [ "$N" -gt 0 ] && [ "$END" = False ] && [ -n "$NEXT" ]; then
  FIRST1=$(jget "$BODY" 'd["data"]["items"][0]["fullname"]')
  call "/api/v1/zhihu/followees?limit=5&offset=$NEXT"
  BODY2="$BODY"
  FIRST2=$(jget "$BODY2" 'd["data"]["items"][0]["fullname"]')
  [ -n "$FIRST2" ] && ok "翻页 offset=$NEXT 有数据（首条 $FIRST2）" || bad "翻页无数据"
  [ "$FIRST1" != "$FIRST2" ] && ok "翻页内容与首页不同（分页生效）" || bad "翻页与首页首条重复"
else
  ok "关注列表已到底或为空（isEnd=$END），跳过翻页"
fi

section "4. 创作列表（分页）"
call '/api/v1/zhihu/contents?limit=5'
[ "$HTTP_CODE" = 200 ] && ok "/zhihu/contents 200" || bad "/zhihu/contents HTTP $HTTP_CODE code=$(jget "$BODY" 'd["code"]')"
N=$(jget "$BODY" 'len(d["data"]["items"])')
ok "首页拿到 $N 条创作"
TITLE=$(jget "$BODY" 'd["data"]["items"][0].get("title","") if d["data"]["items"] else ""')
[ -n "$TITLE" ] && ok "首条标题：${TITLE:0:24}" || ok "创作列表为空（该账号可能没有公开创作）"
END=$(jget "$BODY" 'd["data"]["paging"]["isEnd"]')
NEXT=$(jget "$BODY" 'd["data"]["paging"].get("nextOffset","")')
if [ "$N" -gt 0 ] && [ "$END" = False ] && [ -n "$NEXT" ]; then
  call "/api/v1/zhihu/contents?limit=5&offset=$NEXT"
  BODY2="$BODY"
  T2=$(jget "$BODY2" 'd["data"]["items"][0].get("title","") if d["data"]["items"] else ""')
  [ -n "$T2" ] && ok "翻页 offset=$NEXT 有数据" || bad "翻页无数据"
else
  ok "创作列表已到底或为空（isEnd=$END），跳过翻页"
fi

section "5. 登录后仍可用今日页（只读）"
call /api/v1/today
[ "$HTTP_CODE" = 200 ] && ok "/today 200（登录用户可继续抽卡）" || bad "/today HTTP $HTTP_CODE"

section "6. 无会话必须 401（回归）"
CODE=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$BASE/api/v1/me")
[ "$CODE" = 401 ] && ok "无 Cookie 访问 /me = 401" || bad "无 Cookie 访问 /me = $CODE"

section "7. 浏览器旅程（右上角头像 → 用户页 → 加载更多）"
if have node && [ -d "$ROOT/web/node_modules/playwright" ] && [ -f "$ROOT/web/scripts/journey_zhihu.mjs" ]; then
  UI_OUT=$( cd "$ROOT/web" && node scripts/journey_zhihu.mjs "$BASE" "$SID" 2>&1 )
  UI_RC=$?
  printf '%s\n' "$UI_OUT" | tail -10
  if [ "$UI_RC" -eq 0 ]; then
    ok "浏览器旅程通过（真实 Cookie + 真实渲染）"
  else
    bad "浏览器旅程失败（退出码 $UI_RC）"
  fi
else
  ok "跳过浏览器旅程：未安装 playwright 或脚本缺失"
fi

printf '\n================================\n通过 %d，失败 %d\n================================\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
