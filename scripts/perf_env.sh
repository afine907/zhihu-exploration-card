#!/usr/bin/env bash
# 性能 A/B 的环境准备：一个 PostgreSQL 实例 + 两套互不干扰的库。
#
# 为什么两套库：A（基线）与 B（优化后）必须跑在同样的引擎、同样的数据规模上，
# 但写操作（抽卡）会污染数据，因此各用一套库，用同一份种子装载。
#
# 用法：
#   bash scripts/perf_env.sh up      # 起容器、建库、等就绪
#   bash scripts/perf_env.sh reset   # 清空两套库（供新一轮 A/B 重新装载种子）
#   bash scripts/perf_env.sh down    # 停容器
#   bash scripts/perf_env.sh status
set -uo pipefail

CONTAINER="${PERF_PG_CONTAINER:-ec-perf-pg}"
HOST_PORT="${PERF_PG_PORT:-55433}"
PGUSER="${PERF_PG_USER:-ec}"
PGPASS="${PERF_PG_PASS:-ecpass}"
DB_A="${PERF_DB_A:-exploration_a}"
DB_B="${PERF_DB_B:-exploration_b}"
IMAGE="${PERF_PG_IMAGE:-postgres:16-alpine}"

# Windows 上 docker 偶尔需要绝对路径（GNU timeout 调 .exe 会返回 126）。
DOCKER="${DOCKER_BIN:-docker}"
if ! "$DOCKER" version >/dev/null 2>&1; then
  for cand in "/c/Program Files/Docker/Docker/resources/bin/docker.exe" "/usr/bin/docker"; do
    if [ -x "$cand" ]; then DOCKER="$cand"; break; fi
  done
fi

psql_exec() { "$DOCKER" exec -i "$CONTAINER" psql -U "$PGUSER" -v ON_ERROR_STOP=1 "$@"; }

wait_ready() {
  for _ in $(seq 1 60); do
    if "$DOCKER" exec "$CONTAINER" pg_isready -U "$PGUSER" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "perf_env: PostgreSQL 60s 内未就绪" >&2
  return 1
}

cmd_up() {
  if "$DOCKER" ps -a --format '{{.Names}}' | grep -qx "$CONTAINER"; then
    "$DOCKER" start "$CONTAINER" >/dev/null
  else
    "$DOCKER" run -d --name "$CONTAINER" \
      -p "127.0.0.1:${HOST_PORT}:5432" \
      -e "POSTGRES_USER=${PGUSER}" \
      -e "POSTGRES_PASSWORD=${PGPASS}" \
      -e "POSTGRES_DB=${DB_A}" \
      -e "POSTGRES_INITDB_ARGS=--encoding=UTF8 --locale=C" \
      "$IMAGE" >/dev/null
  fi
  wait_ready || exit 1

  # 第二套库；已存在时 CREATE DATABASE 会报错，这里忽略
  psql_exec -d "$DB_A" -c "CREATE DATABASE ${DB_B}" >/dev/null 2>&1 || true
  echo "perf_env: ${CONTAINER} 就绪，库 ${DB_A} / ${DB_B}，端口 127.0.0.1:${HOST_PORT}"
}

cmd_reset() {
  for db in "$DB_A" "$DB_B"; do
    # 先踢掉残留连接：上一次 A/B 被 Ctrl-C / kill 掉时，服务端可能还挂着
    # 未提交的事务，DROP SCHEMA 会一直等锁，表现为脚本「卡住不动」。
    psql_exec -d "$db" -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity
      WHERE datname = current_database() AND pid <> pg_backend_pid()" >/dev/null 2>&1 || true
    psql_exec -d "$db" -c "SET statement_timeout = '20s'; DROP SCHEMA public CASCADE; CREATE SCHEMA public;" >/dev/null
    echo "perf_env: 已重置 ${db}"
  done
}

cmd_down() {
  "$DOCKER" stop "$CONTAINER" >/dev/null 2>&1 || true
  echo "perf_env: 已停止 ${CONTAINER}"
}

cmd_status() {
  "$DOCKER" ps --filter "name=${CONTAINER}" --format '{{.Names}} {{.Status}} {{.Ports}}'
  psql_exec -d "$DB_A" -tAc "SELECT current_database(), version()" 2>/dev/null | head -1
}

case "${1:-up}" in
  up) cmd_up ;;
  reset) cmd_reset ;;
  down) cmd_down ;;
  status) cmd_status ;;
  *) echo "用法: bash scripts/perf_env.sh {up|reset|down|status}" >&2; exit 2 ;;
esac
