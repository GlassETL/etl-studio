#!/bin/sh
set -e
DATA="${STUDIO_DATA_DIR:-/var/lib/etl-studio/data}"
if [ "$(id -u)" = "0" ]; then
  mkdir -p "$DATA"
  chown -R studio:studio "$DATA" 2>/dev/null || true
  if command -v runuser >/dev/null 2>&1; then
    exec runuser -u studio -- /usr/local/bin/studio "$@"
  fi
  exec su -s /bin/sh studio -c 'exec /usr/local/bin/studio "$@"' -- "$@"
fi
exec /usr/local/bin/studio "$@"
