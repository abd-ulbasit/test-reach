#!/usr/bin/env bash
# The fixed rule: top-level tests, files in byte order, declaration order, every Nth (default 11) from the first.
set -euo pipefail
. "$(dirname "$0")/env.sh"
N=${1:-11}
cd "$SRC/test/e2e"
for f in $(printf '%s\n' *_test.go | LC_ALL=C sort); do
  { grep -oE '^func Test[A-Za-z0-9_]*\(' "$f" || true; } | sed -E "s/^func (.*)\($/$f	\1/"
done | awk -v n="$N" 'NR % n == 1'
