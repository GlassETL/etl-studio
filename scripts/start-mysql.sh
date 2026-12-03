#!/usr/bin/env bash
# Start a dedicated local MySQL 8.0 for ETL Studio (127.0.0.1:13306).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DATA="$ROOT/.local/mysql-data"
RUNDIR="$ROOT/.local/mysql-run"
MYSQLBIN="${MYSQL_BIN:-/opt/mysql/bin}"
mkdir -p "$DATA" "$RUNDIR"
if [[ ! -d "$DATA/mysql" ]]; then
  "$MYSQLBIN/mysqld" --datadir="$DATA" --initialize-insecure --user="$(id -un)" --log-error="$RUNDIR/init.log"
fi
if ! "$MYSQLBIN/mysqladmin" --socket="$RUNDIR/mysql.sock" ping >/dev/null 2>&1; then
  "$MYSQLBIN/mysqld" \
    --datadir="$DATA" \
    --basedir="${MYSQL_BASEDIR:-/opt/mysql}" \
    --port=13306 \
    --bind-address=127.0.0.1 \
    --socket="$RUNDIR/mysql.sock" \
    --pid-file="$RUNDIR/mysqld.pid" \
    --mysqlx=0 \
    --log-error="$RUNDIR/mysqld.log" \
    --server-id=17 \
    --skip-networking=0 &
  for _ in $(seq 1 80); do
    if "$MYSQLBIN/mysqladmin" --socket="$RUNDIR/mysql.sock" ping >/dev/null 2>&1; then
      break
    fi
    sleep 0.15
  done
fi
"$MYSQLBIN/mysql" --socket="$RUNDIR/mysql.sock" -uroot <<'SQL'
CREATE DATABASE IF NOT EXISTS etl_studio CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE DATABASE IF NOT EXISTS etl_studio_test CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS 'studio'@'127.0.0.1' IDENTIFIED BY 'studio-dev-only';
GRANT ALL ON etl_studio.* TO 'studio'@'127.0.0.1';
GRANT ALL ON etl_studio_test.* TO 'studio'@'127.0.0.1';
FLUSH PRIVILEGES;
SQL
echo "MySQL ready on 127.0.0.1:13306 (user studio, local development only)"
