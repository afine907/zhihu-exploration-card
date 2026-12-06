#!/usr/bin/env bash
# 性能 A/B 编排：同一台机器上同时跑「基线」与「优化后」两套，交替采集后生成报告。
#
#   A = ../zhihu_s3-baseline（git worktree，指向 main@8e2388b）
#   B = 当前工作树
#
# 两侧各自构建 API 二进制与前端 dist，分别连独立的 PostgreSQL 库，
# 保证写操作（抽卡）互不污染，读口径完全一致。
#
# 用法：
#   bash scripts/perf_ab.sh                       # 5 轮压测 + 3 轮浏览器探针
#   bash scripts/perf_ab.sh --rounds 3 --vus 20 --duration 10s
#   bash scripts/perf_ab.sh --skip-build          # 复用已构建的产物
#
# 产物：perf/out/load-{a,b}-N.json、probe-{a,b}-N.json，报告 docs/perf-report.md
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BASE_WT="${PERF_BASELINE_WORKTREE:-$(cd "$ROOT/.." && pwd)/zhihu_s3-baseline}"
OUT="$ROOT/perf/out"
ROUNDS=5
PROBE_ROUNDS=3
VUS=50
DURATION=20s
WARMUP=3s
SKIP_BUILD=0
NO_SERVERS=0

PORT_A=8791
PORT_B=8792
# 探针走「带 gzip 的静态代理」，与线上 Nginx 形态一致；
# Go 的 -web 形态默认不压缩，直接测会把 FCP/LCP 测慢 1.3s 以上。
PROXY_A=8891
PROXY_B=8892
DB_A="exploration_a"
DB_B="exploration_b"
PG_HOST_PORT="${PERF_PG_PORT:-55433}"
PG_USER="${PERF_PG_USER:-ec}"
PG_PASS="${PERF_PG_PASS:-ecpass}"
FIXED_NOW="2026-12-06T09:00:00+08:00"

while [ $# -gt 0 ]; do
  case "$1" in
    --rounds) ROUNDS="$2"; shift 2 ;;
    --probe-rounds) PROBE_ROUNDS="$2"; shift 2 ;;
    --vus) VUS="$2"; shift 2 ;;
    --duration) DURATION="$2"; shift 2 ;;
    --skip-build) SKIP_BUILD=1; shift ;;
    --no-servers) NO_SERVERS=1; SKIP_BUILD=1; shift ;;
    *) echo "未知参数: $1" >&2; exit 2 ;;
  esac
done

say() { printf '\033[1m== %s\033[0m\n' "$*"; }

# MSYS 的 /d/... 路径传给原生 node.exe 时不一定被转换，统一转成 Windows 路径最稳。
win() { cygpath -w "$1" 2>/dev/null || printf '%s' "$1"; }
die() { printf '\033[31m%s\033[0m\n' "$*" >&2; exit 1; }

[ -d "$BASE_WT/server" ] || die "找不到基线 worktree：$BASE_WT（先 git worktree add ../zhihu_s3-baseline 8e2388b）"
mkdir -p "$OUT"

dns_a="postgres://${PG_USER}:${PG_PASS}@127.0.0.1:${PG_HOST_PORT}/${DB_A}?sslmode=disable"
dns_b="postgres://${PG_USER}:${PG_PASS}@127.0.0.1:${PG_HOST_PORT}/${DB_B}?sslmode=disable"

PID_A=""
PID_B=""
PID_PA=""
PID_PB=""
cleanup() {
  [ -n "$PID_PA" ] && kill "$PID_PA" 2>/dev/null
  [ -n "$PID_PB" ] && kill "$PID_PB" 2>/dev/null
  [ -n "$PID_A" ] && kill "$PID_A" 2>/dev/null
  [ -n "$PID_B" ] && kill "$PID_B" 2>/dev/null
  wait 2>/dev/null
}
trap cleanup EXIT INT TERM

wait_ready() {
  local url="$1" name="$2"
  for _ in $(seq 1 60); do
    if curl -fsS --max-time 2 "$url/readyz" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  die "$name 30s 内未就绪：$url"
}

# 端口清理：上一次 A/B 被 Ctrl-C / 超时打断时，api/代理进程可能残留并占着端口，
# 新的一侧会静默启动失败，wait_ready 却因为「旧进程还在响应」而通过。
free_port() {
  local port="$1"
  if command -v powershell >/dev/null 2>&1; then
    powershell -NoProfile -Command "Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue | Select-Object -ExpandProperty OwningProcess -Unique | ForEach-Object { Stop-Process -Id \$_ -Force -ErrorAction SilentlyContinue }" >/dev/null 2>&1 || true
  fi
}

if [ "$NO_SERVERS" -eq 1 ]; then
  # 服务由外部启动（Windows 上用 DSH 的后台作业更稳）：
  # 这里只校验四个端口都可访问，然后直接进入采集。
  say "0-3/5 复用已在运行的服务（--no-servers）"
  wait_ready "http://127.0.0.1:$PORT_A" "A" || die "A 不可用"
  wait_ready "http://127.0.0.1:$PORT_B" "B" || die "B 不可用"
  curl -fsS --max-time 3 "http://127.0.0.1:$PROXY_A/" >/dev/null || die "代理 A 不可用（$PROXY_A）"
  curl -fsS --max-time 3 "http://127.0.0.1:$PROXY_B/" >/dev/null || die "代理 B 不可用（$PROXY_B）"
else
  say "0/5 准备数据库与基线 worktree"
  bash "$ROOT/scripts/perf_env.sh" up || die "PostgreSQL 启动失败"
  bash "$ROOT/scripts/perf_env.sh" reset || die "数据库重置失败"

  # 基线 worktree 没有 node_modules；用 junction/软链复用当前树的依赖，避免重复安装。
  if [ ! -e "$BASE_WT/web/node_modules" ]; then
    say "   为基线 worktree 链接 node_modules"
    if command -v powershell >/dev/null 2>&1; then
      powershell -NoProfile -Command "New-Item -ItemType Junction -Path '$(cygpath -w "$BASE_WT/web/node_modules" 2>/dev/null || echo "$BASE_WT/web/node_modules")' -Target '$(cygpath -w "$ROOT/web/node_modules" 2>/dev/null || echo "$ROOT/web/node_modules")' | Out-Null"
    else
      ln -s "$ROOT/web/node_modules" "$BASE_WT/web/node_modules"
    fi
  fi

  if [ "$SKIP_BUILD" -eq 0 ]; then
    say "1/5 构建 A（基线）"
    ( cd "$BASE_WT/server" && go build -o "$OUT/api-a.exe" ./cmd/api ) || die "基线 API 构建失败"
    ( cd "$BASE_WT/web" && npm run build >/dev/null ) || die "基线前端构建失败"
    say "2/5 构建 B（优化后）"
    ( cd "$ROOT/server" && go build -o "$OUT/api-b.exe" ./cmd/api ) || die "优化 API 构建失败"
    ( cd "$ROOT/server" && go build -o "$OUT/loadgen.exe" ./cmd/loadgen ) || die "loadgen 构建失败"
    ( cd "$ROOT/web" && npm run build >/dev/null ) || die "优化前端构建失败"
  else
    say "1-2/5 跳过构建"
  fi

  for port in "$PORT_A" "$PORT_B" "$PROXY_A" "$PROXY_B"; do free_port "$port"; done
  sleep 1

  say "3/5 启动两侧服务（API A:$PORT_A / B:$PORT_B；静态代理 A:$PROXY_A / B:$PROXY_B，gzip 开启）"
  DATABASE_URL="$dns_a" GZIP_ENABLED=0 "$OUT/api-a.exe" -storage postgres -addr "127.0.0.1:$PORT_A" \
    -web "$BASE_WT/web/dist" -fixed-now "$FIXED_NOW" -seed=true >"$OUT/server-a.log" 2>&1 &
  PID_A=$!
  DATABASE_URL="$dns_b" GZIP_ENABLED=0 "$OUT/api-b.exe" -storage postgres -addr "127.0.0.1:$PORT_B" \
    -web "$ROOT/web/dist" -fixed-now "$FIXED_NOW" -seed=true >"$OUT/server-b.log" 2>&1 &
  PID_B=$!

  wait_ready "http://127.0.0.1:$PORT_A" "A" || die "A 未就绪，见 $OUT/server-a.log"
  wait_ready "http://127.0.0.1:$PORT_B" "B" || die "B 未就绪，见 $OUT/server-b.log"

  # gzip 静态代理：托管各自的 dist，/api 反代到对应 API 端口
  node "$(win "$ROOT/scripts/perf_static_proxy.mjs")" "$(win "$BASE_WT/web/dist")" "http://127.0.0.1:$PORT_A" "$PROXY_A" >"$OUT/proxy-a.log" 2>&1 &
  PID_PA=$!
  node "$(win "$ROOT/scripts/perf_static_proxy.mjs")" "$(win "$ROOT/web/dist")" "http://127.0.0.1:$PORT_B" "$PROXY_B" >"$OUT/proxy-b.log" 2>&1 &
  PID_PB=$!
  for _ in $(seq 1 30); do
    if curl -fsS --max-time 2 "http://127.0.0.1:$PROXY_A/" >/dev/null 2>&1 && curl -fsS --max-time 2 "http://127.0.0.1:$PROXY_B/" >/dev/null 2>&1; then break; fi
    sleep 1
  done
fi

say "4/5 负载测试（$ROUNDS 轮 × ${VUS} VU × $DURATION，交替顺序）"
for r in $(seq 1 "$ROUNDS"); do
  if [ $((r % 2)) -eq 1 ]; then order="a b"; else order="b a"; fi
  for side in $order; do
    if [ "$side" = "a" ]; then port=$PORT_A; else port=$PORT_B; fi
    "$OUT/loadgen.exe" -base "http://127.0.0.1:$port" -vus "$VUS" -duration "$DURATION" -warmup "$WARMUP" \
      -out "$OUT/load-$side-$r.json" | sed "s/^/  [$side#$r] /"
  done
done

say "5/5 浏览器探针（$PROBE_ROUNDS 轮）"
for r in $(seq 1 "$PROBE_ROUNDS"); do
  if [ $((r % 2)) -eq 1 ]; then order="a b"; else order="b a"; fi
  for side in $order; do
    if [ "$side" = "a" ]; then port=$PORT_A; else port=$PORT_B; fi
    if [ "$side" = "a" ]; then proxy=$PROXY_A; else proxy=$PROXY_B; fi
    ( cd "$ROOT/web" && node scripts/perf_probe.mjs "http://127.0.0.1:$proxy" "$(win "$OUT/probe-$side-$r.json")" "$side-r$r" ) \
      | sed "s/^/  [$side#$r] /"
  done
done

cleanup
PID_A=""; PID_B=""; PID_PA=""; PID_PB=""

say "汇总"
node "$(win "$ROOT/scripts/perf_report.mjs")" "$(win "$OUT")" "$(win "$ROOT/docs/perf-report.md")"
echo
echo "原始数据：$OUT"
echo "报告：$ROOT/docs/perf-report.md"
