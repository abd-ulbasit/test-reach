#!/usr/bin/env bash
# One top-level test in its own process. Usage: run-one.sh TESTNAME
set -euo pipefail
[ "${CLEAN:-}" = 1 ] || exec sudo env -i $("$(dirname "$0")/start-env.sh") bash "$(realpath "$0")" "$@"
. "$(dirname "$0")/env.sh"
. "$RUN_DIR/test-env.sh"
cd "$SRC/test/e2e"
exec "$SRC/dist/e2e.test" -test.run "^$1\$" -test.v -test.timeout 5m
