#!/bin/sh
# curator 在 104 宿主机上的启动包装：加载 LLM/知乎配置与服务器 .env，
# 再拼出宿主机直连 PostgreSQL 的 DATABASE_URL（不额外保存数据库密码）。
set -a
. /etc/curator.env
. /opt/zhihu-exploration-card/.env
set +a
export DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${PG_HOST_PORT:-55432}/${POSTGRES_DB}?sslmode=disable"
exec /usr/local/bin/curator "$@"
