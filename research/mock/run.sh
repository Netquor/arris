#!/bin/bash
# Launch the offline CODA6X web UI. Nothing in the firmware tree is modified.
set -e
MOCK="$(cd "$(dirname "$0")" && pwd)"
APP="$MOCK/tree"

# Rebuild the runnable copy if it is missing or older than the source app.
if [ ! -d "$APP" ] || [ "$MOCK/../work/rootfs/www/hitron/index.php" -nt "$APP/index.php" ]; then
  "$MOCK/mktree.sh" >/dev/null
  # refresh the timestamp so we do not rebuild on every start
  touch "$APP/index.php"
fi

export PATH="$MOCK/bin:$PATH"
mkdir -p /tmp/php_cache /tmp/sess

[ -f "$MOCK/state.json" ] || "$MOCK/seed.py"

# The app expects to run with its own directory as CWD (lighttpd/php-fpm do this
# on the device); Fat-Free resolves app/... and AUTOLOAD relative to it.
cd "$APP"
exec /opt/homebrew/opt/php@8.1/bin/php \
  -d auto_prepend_file="$MOCK/prepend.php" \
  -d session.save_path=/tmp/sess \
  -d date.timezone=UTC \
  -d display_errors=1 \
  -d error_reporting="E_ALL & ~E_DEPRECATED & ~E_NOTICE & ~E_WARNING" \
  -d opcache.enable=0 \
  -S 127.0.0.1:8080 \
  -t "$APP" \
  "$MOCK/router.php"
