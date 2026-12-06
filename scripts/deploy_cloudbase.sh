#!/usr/bin/env bash
# 【历史脚本】当前 CloudBase 发版流程见 docs/cloudbase-runbook.md（一条命令）。
# 本脚本保留作早期 P0~P6 流程的参考，不再维护；其中的 PGHOST 方案已不可用
# （CloudBase 微型规格 PG 无法被云托管直连，现用 Neon）。
#
# CloudBase 云托管部署计划（可执行 / 幂等 / 分阶段带检查点）
#
#   bash scripts/deploy_cloudbase.sh --dry-run     # 只打印将要执行的动作，不产生任何副作用
#   bash scripts/deploy_cloudbase.sh               # 按 P0→P6 执行
#
# 可选参数：
#   --with-local-image   部署前先本地构建镜像并用 SQLite 起一次（验证 Dockerfile 本身）
#   --no-wait            不等待云端构建完成（CI 里通常要等，人工排查可以不等）
#   --yes                跳过脚本自己的确认提示（CI 用）
#
# 配置来源（优先级从高到低）：进程环境变量 > deploy/.env.cloudbase > 脚本默认值
# 该文件包含数据库密码，已在 .gitignore 中排除，不要提交。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 1

DRY_RUN=0
SKIP_LOCAL=1
NO_WAIT=0
ASSUME_YES=0
for arg in "$@"; do
  case "$arg" in
    --dry-run)          DRY_RUN=1 ;;
    --with-local-image) SKIP_LOCAL=0 ;;
    --no-wait)          NO_WAIT=1 ;;
    --yes|-y)           ASSUME_YES=1 ;;
    -h|--help)          sed -n '2,16p' "$0"; exit 0 ;;
    *) echo "未知参数：$arg（--help 看用法）"; exit 2 ;;
  esac
done

PASS=0
FAIL=0
step() { printf '\n\033[1m== %s ==\033[0m\n' "$*"; }
ok()   { PASS=$((PASS + 1)); printf '  \033[32m✓\033[0m %s\n' "$*"; }
warn() { printf '  \033[33m!\033[0m %s\n' "$*"; }
bad()  { FAIL=$((FAIL + 1)); printf '  \033[31m✗\033[0m %s\n' "$*"; }
die()  { printf '\n\033[31m中止：\033[0m%s\n' "$*"; exit 1; }
run()  { if [ "$DRY_RUN" = 1 ]; then printf '  [dry-run] %s\n' "$*"; else "$@"; fi; }

# ---------------------------------------------------------------- P0 自检
step "P0 工具链与仓库自检"

command -v tcb >/dev/null 2>&1 || die "缺少 CloudBase CLI：npm i -g @cloudbase/cli"
ok "tcb 已安装（$(tcb -v 2>/dev/null | head -1)）"
command -v curl >/dev/null 2>&1 || die "缺少 curl"
if command -v python >/dev/null 2>&1; then
  PY=python
elif command -v python3 >/dev/null 2>&1; then
  PY=python3
else
  die "缺少 python（用于生成环境变量 JSON，e2e 脚本也依赖它）"
fi

[ -f Dockerfile ] || die "仓库根目录缺少 Dockerfile —— 云托管只认 --source 根目录下的 Dockerfile"
ok "Dockerfile 位于仓库根目录"

# ---------------------------------------------------------------- 配置加载
step "P1 读取部署配置"

ENV_FILE="${CLOUDBASE_ENV_FILE:-deploy/.env.cloudbase}"
if [ -f "$ENV_FILE" ]; then
  # 逐行读取而不是 source：
  #   1) 进程环境变量优先级更高（CI 里密钥由 Secret 注入，不应被文件覆盖）
  #   2) 兼容 Windows 编辑器写出的 CRLF
  while IFS= read -r _line; do
    case "$_line" in ''|'#'*) continue ;; esac
    _key="${_line%%=*}"
    _val="${_line#*=}"
    _key="$(printf '%s' "$_key" | tr -d '[:space:]')"
    case "$_key" in ''|*[!A-Za-z0-9_]*) continue ;; esac
    if [ -z "${!_key:-}" ]; then
      export "$_key=$_val"
    fi
  done < <(tr -d '\r' <"$ENV_FILE")
  unset _line _key _val
  ok "已加载 $ENV_FILE（进程已有的环境变量优先）"
else
  warn "未找到 $ENV_FILE，仅使用环境变量与默认值（数据库连接信息必须从环境变量给）"
fi

TCB_ENV_ID="${TCB_ENV_ID:-flying-locust-d6gfrebk282e111e0}"
SERVICE_NAME="${SERVICE_NAME:-zhihu-exploration-card}"
PORT="${PORT:-8080}"
ok "目标环境 ${TCB_ENV_ID} / 服务 ${SERVICE_NAME} / 端口 ${PORT}"

tcb env list 2>/dev/null | grep -q "$TCB_ENV_ID" \
  && ok "账号下可见该环境" \
  || die "看不到环境 $TCB_ENV_ID —— 先执行 tcb login（国际站需 TCB_IS_INTL=true）"

# ---------------------------------------------------------------- 数据库
step "P2 数据库连接校验"

if [ -z "${DATABASE_URL:-}" ] && [ -z "${PGHOST:-}" ]; then
  cat <<'EOF'
  ✗ 没有数据库连接信息。
    打开控制台「数据库 → 连接信息」，把 host/port/user/password/database 填进
    deploy/.env.cloudbase（从 deploy/.env.cloudbase.example 复制），二选一：
      DATABASE_URL=postgres://user:pass@host:5432/db?sslmode=require
      PGHOST=... PGPORT=5432 PGUSER=... PGPASSWORD=... PGDATABASE=...
EOF
  die "缺少 DATABASE_URL 或 PGHOST"
fi

if [ -z "${DATABASE_URL:-}" ]; then
  if [ -z "${PGSSLMODE:-}" ]; then
    PGSSLMODE=disable
    warn "PGSSLMODE 未设置，按 disable 尝试：微型规格实例不支持 SSL（控制台「配置 → SSL 配置」可确认）"
    warn "若你的实例是标准规格并已开启 SSL，请显式设 PGSSLMODE=require"
  fi
  export PGSSLMODE
  ok "使用拆散字段：用户 ${PGUSER:-?} @ ${PGHOST}:${PGPORT:-5432} sslmode=${PGSSLMODE}"
else
  case "$DATABASE_URL" in
    *sslmode=*) ok "使用 DATABASE_URL（含 sslmode）" ;;
    *)          warn "DATABASE_URL 未带 sslmode，托管 PG 建议补 ?sslmode=require" ;;
  esac
fi

# 生成 --env-params（整包覆盖语义：这里一次性列全所有变量）
ENV_JSON="$(DATABASE_URL="${DATABASE_URL:-}" PGHOST="${PGHOST:-}" PGPORT="${PGPORT:-}" \
  PGUSER="${PGUSER:-}" PGPASSWORD="${PGPASSWORD:-}" PGDATABASE="${PGDATABASE:-}" \
  PGSSLMODE="${PGSSLMODE:-}" APP_ENV="${APP_ENV:-production}" \
  ALLOWED_ORIGINS="${ALLOWED_ORIGINS:-}" COOKIE_SECURE="${COOKIE_SECURE:-true}" \
  SEED="${SEED:-true}" TZ="${TZ:-Asia/Shanghai}" WEB_DIR="${WEB_DIR:-/app/web}" \
  PORT="${PORT}" STORAGE="${STORAGE:-postgres}" \
  ZHIHU_OAUTH_APP_ID="${ZHIHU_OAUTH_APP_ID:-}" ZHIHU_OAUTH_APP_KEY="${ZHIHU_OAUTH_APP_KEY:-}" \
  ZHIHU_ACCESS_SECRET="${ZHIHU_ACCESS_SECRET:-}" ZHIHU_OAUTH_REDIRECT_URI="${ZHIHU_OAUTH_REDIRECT_URI:-}" \
  "$PY" - <<'PY'
import json, os
defaults = {
    "STORAGE": "postgres", "APP_ENV": "production", "COOKIE_SECURE": "true",
    "SEED": "true", "TZ": "Asia/Shanghai", "WEB_DIR": "/app/web", "PORT": "8080",
}
keys = list(defaults) + [
    "DATABASE_URL", "PGHOST", "PGPORT", "PGUSER", "PGPASSWORD", "PGDATABASE", "PGSSLMODE",
    "ALLOWED_ORIGINS", "ZHIHU_OAUTH_APP_ID", "ZHIHU_OAUTH_APP_KEY",
    "ZHIHU_ACCESS_SECRET", "ZHIHU_OAUTH_REDIRECT_URI",
]
out = {k: os.environ.get(k, "") for k in keys}
for k, v in defaults.items():
    out[k] = out.get(k) or v
print(json.dumps({k: v for k, v in out.items() if v}, ensure_ascii=False))
PY
)" || die "生成环境变量 JSON 失败"

[ -n "$ENV_JSON" ] || die "环境变量 JSON 为空"

SECRET_KEYS="PGPASSWORD DATABASE_URL ZHIHU_ACCESS_SECRET ZHIHU_OAUTH_APP_KEY"
printf '%s' "$ENV_JSON" | "$PY" -c '
import json, sys
d = json.load(sys.stdin)
mask = set(sys.argv[1].split())
for k in d:
    print("    %-24s = %s" % (k, "***" if k in mask else d[k]))
' "$SECRET_KEYS" || die "环境变量 JSON 不是合法 JSON"
ok "环境变量已组装（共 $(printf '%s' "$ENV_JSON" | "$PY" -c 'import json,sys;print(len(json.load(sys.stdin)))') 项，密钥已打码）"

[ -n "${ALLOWED_ORIGINS:-}" ] || warn "ALLOWED_ORIGINS 为空 —— 首次部署后脚本会再自动回填服务域名并重发一次"

# ---------------------------------------------------------------- 本地镜像
step "P3 本地镜像验证（可选）"
if [ "$SKIP_LOCAL" = 1 ]; then
  warn "已跳过（加 --with-local-image 可验证 Dockerfile 与大包体积）"
else
  command -v docker >/dev/null 2>&1 || die "指定了 --with-local-image 但没有 docker"
  run docker build -f Dockerfile -t "$SERVICE_NAME:local" . || die "镜像构建失败"
  ok "镜像构建成功"
  CID="$(docker run -d --rm -p 18080:8080 -e STORAGE=sqlite "$SERVICE_NAME:local")" || die "容器启动失败"
  sleep 3
  CODE="$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18080/healthz || true)"
  docker stop "$CID" >/dev/null 2>&1 || true
  [ "$CODE" = "200" ] && ok "本地容器 /healthz = 200" || bad "本地容器 /healthz = ${CODE:-无响应}"
fi

# ---------------------------------------------------------------- 部署
step "P4 部署到云托管（代码部署，平台按根目录 Dockerfile 构建）"

DEPLOY_CMD=(tcb cloudrun deploy -e "$TCB_ENV_ID" -s "$SERVICE_NAME" --source . \
  --port "$PORT" --env-params "$ENV_JSON" --force)
[ "$NO_WAIT" = 1 ] || DEPLOY_CMD+=(--wait)
[ -n "${VPC_CONFIG_JSON:-}" ] && DEPLOY_CMD+=(--vpc-config "$VPC_CONFIG_JSON")

if [ "$DRY_RUN" = 1 ]; then
  printf '  [dry-run] tcb cloudrun deploy -e %s -s %s --source . --port %s --env-params <见 P2 清单，密钥不外显> --force%s\n' \
    "$TCB_ENV_ID" "$SERVICE_NAME" "$PORT" "$([ "$NO_WAIT" = 1 ] && echo '' || echo ' --wait')"
else
  if [ "$ASSUME_YES" = 0 ]; then
    printf '  即将执行：tcb cloudrun deploy -e %s -s %s --port %s --wait\n' \
      "$TCB_ENV_ID" "$SERVICE_NAME" "$PORT"
    printf '  继续？[y/N] '
    read -r _ans || _ans=""
    case "$_ans" in y|Y|yes|YES) ;; *) die "已取消" ;; esac
  fi
  "${DEPLOY_CMD[@]}" || die "部署失败 —— 排查：tcb cloudrun logs -e $TCB_ENV_ID（构建日志 logs build / 运行日志 logs process）"
  ok "部署命令返回成功"
fi

# ---------------------------------------------------------------- 域名
step "P5 解析服务访问域名"

DOMAIN=""
LIST_OUT="$(tcb cloudrun list -e "$TCB_ENV_ID" --json 2>/dev/null || tcb cloudrun list -e "$TCB_ENV_ID" 2>/dev/null || true)"
if [ -n "$LIST_OUT" ]; then
  DOMAIN="$(printf '%s' "$LIST_OUT" | grep -Eo 'https://[a-z0-9.-]+\.app\.tcloudbase\.com' | head -1)"
fi
[ -z "$DOMAIN" ] && [ -n "${DOMAIN_HINT:-}" ] && DOMAIN="$DOMAIN_HINT"

if [ "$DRY_RUN" = 1 ]; then
  printf '  [dry-run] 将从 tcb cloudrun list 中提取 *.app.tcloudbase.com 域名\n'
elif [ -n "$DOMAIN" ]; then
  ok "服务域名 ${DOMAIN}"
else
  warn "未能从 CLI 输出解析到域名，请到控制台「云托管 → 服务详情」复制默认域名，"
  warn "然后写进 $ENV_FILE 的 DOMAIN_HINT= 后重跑本脚本（会跳过重复部署）"
fi

# ---------------------------------------------------------------- 回填 origin
if [ -n "$DOMAIN" ] && [ -z "${ALLOWED_ORIGINS:-}" ] && [ "$DRY_RUN" = 0 ]; then
  step "P5b 回填 ALLOWED_ORIGINS 并重新部署"
  ok "APP_ENV=production 且 ALLOWED_ORIGINS 为空会拒绝全部写请求，必须回填"
  ALLOWED_ORIGINS="$DOMAIN"
  export ALLOWED_ORIGINS
  ENV_JSON="$(printf '%s' "$ENV_JSON" | "$PY" -c '
import json, os, sys
d = json.load(sys.stdin)
d["ALLOWED_ORIGINS"] = os.environ["ALLOWED_ORIGINS"]
print(json.dumps(d, ensure_ascii=False))
')"
  DEPLOY_CMD=(tcb cloudrun deploy -e "$TCB_ENV_ID" -s "$SERVICE_NAME" --source . \
    --port "$PORT" --env-params "$ENV_JSON" --force)
  [ "$NO_WAIT" = 1 ] || DEPLOY_CMD+=(--wait)
  "${DEPLOY_CMD[@]}" && ok "已带上 ALLOWED_ORIGINS=${ALLOWED_ORIGINS} 重新部署" \
    || bad "回填部署失败"
fi

# ---------------------------------------------------------------- 验收
step "P6 线上验收"

if [ "$DRY_RUN" = 1 ]; then
  printf '  [dry-run] curl $DOMAIN/healthz; curl $DOMAIN/readyz; bash scripts/e2e_smoke.sh $DOMAIN\n'
elif [ -z "$DOMAIN" ]; then
  warn "没有域名，跳过验收（拿到域名后单独执行 scripts/e2e_smoke.sh <域名>）"
else
  for _i in 1 2 3 4 5 6 7 8 9 10; do
    _code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$DOMAIN/healthz" || true)"
    [ "$_code" = "200" ] && break
    sleep 6
  done
  [ "${_code:-}" = "200" ] && ok "GET /healthz = 200" || bad "GET /healthz = ${_code:-无响应}（冷启动或实例启动失败，看 logs process）"

  _ready="$(curl -s -o /dev/null -w '%{http_code}' --max-time 15 "$DOMAIN/readyz" || true)"
  [ "$_ready" = "200" ] && ok "GET /readyz = 200（含依赖检查）" || bad "GET /readyz = ${_ready:-无响应}（多半是数据库连不上）"

  if bash scripts/e2e_smoke.sh "$DOMAIN"; then
    ok "e2e 联调断言全部通过"
  else
    bad "e2e 有断言失败（用 ORIGIN=<域名> 覆盖来源再试一次可排查跨域问题）"
  fi
fi

# ---------------------------------------------------------------- 状态与总结
if [ "$DRY_RUN" = 0 ] && [ -n "$DOMAIN" ]; then
  {
    echo "DEPLOY_AT=$(date -Iseconds)"
    echo "ENV_ID=$TCB_ENV_ID"
    echo "SERVICE=$SERVICE_NAME"
    echo "DOMAIN=$DOMAIN"
    echo "ALLOWED_ORIGINS=${ALLOWED_ORIGINS:-}"
  } >deploy/.deploy-state
  ok "部署状态已写入 deploy/.deploy-state（已在 .gitignore 中）"
fi

printf '\n\033[1m== 汇总 ==\033[0m\n'
printf '  通过 %d 项，失败 %d 项\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ] || exit 1

cat <<EOF

下一步（必须人工完成）：
  1) 把知乎开放平台的 redirect_uri 登记为：
       ${DOMAIN:-https://<服务域名>}/api/v1/auth/zhihu/callback
  2) 若上面第 1 步用了新域名，把 ZHIHU_OAUTH_REDIRECT_URI 写进 $ENV_FILE 并重跑本脚本。
  3) 拿到知乎 oauthAppKey 后填入 server/internal/zhihu/config.go 的 BuiltinAppKey，
     重新部署即可端到端验证登录链路。
EOF
