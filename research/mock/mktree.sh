#!/bin/bash
# Build the runnable app tree for the mock.
#
# Copies the firmware's web app to mock/tree and applies ONE compatibility
# change, needed because the app was written for PHP 5 and we run it on 8.1:
#   - lib/base.php: Fat-Free's error handler turns every E_WARNING into a 500.
#     On PHP 5 most of these were E_NOTICE (ignored by the framework), so we
#     exclude E_WARNING/E_DEPRECATED to restore the original behaviour.
#
# The extracted firmware under work/rootfs is never modified.
set -e
MOCK="$(cd "$(dirname "$0")" && pwd)"
SRC="$MOCK/../work/rootfs/www/hitron"
DST="$MOCK/tree"

rm -rf "$DST"
cp -R "$SRC" "$DST"

python3 - "$DST/lib/base.php" <<'PY'
import sys
p = sys.argv[1]
s = open(p).read()
old = "if ($level & error_reporting()) {"
new = "if ($level & error_reporting() & ~(E_WARNING|E_DEPRECATED)) {"
if old not in s:
    raise SystemExit("base.php: handler line not found (already patched?)")
open(p, "w").write(s.replace(old, new, 1))
print("patched", p)
PY
