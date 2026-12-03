#!/usr/bin/env bash
# 备份 Studio 元数据库（不含密钥目录与运行产物）。默认写入 ./backups。
set -euo pipefail
HOST="${STUDIO_MYSQL_HOST:-127.0.0.1}"
PORT="${STUDIO_MYSQL_PORT:-13306}"
USER="${STUDIO_MYSQL_USER:-studio}"
PASS="${STUDIO_MYSQL_PASSWORD:-studio-dev-only}"
DB="${STUDIO_MYSQL_DB:-etl_studio}"
DUMP="${MYSQLDUMP_BIN:-/opt/mysql/bin/mysqldump}"
OUT_DIR="${1:-$(cd "$(dirname "$0")/.." && pwd)/backups}"
mkdir -p "$OUT_DIR"
STAMP=$(TZ=Asia/Shanghai date +%Y%m%d-%H%M%S)
FILE="$OUT_DIR/etl_studio-$STAMP.sql"
"$DUMP" --host="$HOST" --port="$PORT" --user="$USER" --password="$PASS" \
  --single-transaction --no-tablespaces --routines --default-character-set=utf8mb4 \
  "$DB" > "$FILE"
echo "$FILE"
