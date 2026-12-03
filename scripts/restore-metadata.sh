#!/usr/bin/env bash
# 从 mysqldump 恢复元数据库。会覆盖目标库中的同名表，执行前请确认已备份。
set -euo pipefail
FILE="${1:-}"
if [[ -z "$FILE" || ! -f "$FILE" ]]; then
  echo "用法：$0 <backup.sql>" >&2
  exit 1
fi
HOST="${STUDIO_MYSQL_HOST:-127.0.0.1}"
PORT="${STUDIO_MYSQL_PORT:-13306}"
USER="${STUDIO_MYSQL_USER:-studio}"
PASS="${STUDIO_MYSQL_PASSWORD:-studio-dev-only}"
DB="${STUDIO_MYSQL_DB:-etl_studio}"
MYSQL="${MYSQL_BIN:-/opt/mysql/bin/mysql}"
"$MYSQL" --host="$HOST" --port="$PORT" --user="$USER" --password="$PASS" --default-character-set=utf8mb4 \
  "$DB" < "$FILE"
echo "已恢复 $FILE -> $DB"
