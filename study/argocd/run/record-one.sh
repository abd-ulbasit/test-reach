#!/usr/bin/env bash
# Records one test with servers that are started for it alone. A value that an earlier test made
# a server load would otherwise be missing from the record (see docs/DESIGN.md).
#
#   record-one.sh TEST OUT_DIR      the recording goes to OUT_DIR/TEST
#
# With INSIDE=1 this is the command that runs under the recorder.
set -euo pipefail
[ "$(id -u)" = 0 ] || exec sudo -E env "PATH=$PATH" "HOME=$HOME" bash "$0" "$@"
. "$(dirname "$0")/env.sh"
: "${REACH:?path of the reach program}"
name=$1 out=$2
if [ "${INSIDE:-}" != 1 ]; then
  "$RUN_DIR/down.sh" > /dev/null 2>&1 || true
  mkdir -p "$out"
  INSIDE=1 exec "$REACH" record -o "$out/$name" -ignore "$WORK/logs" -ignore "$out" -- bash "$0" "$name" "$out"
fi
"$RUN_DIR/up.sh" > "$out/$name.up.log" 2>&1
"$REACH" mark -setup
rc=0
"$RUN_DIR/run-one.sh" "$name" > "$out/$name.log" 2>&1 || rc=$?
status=fail
if grep -q "^--- SKIP: $name " "$out/$name.log"; then status=skip
elif [ "$rc" = 0 ] && grep -q "^--- PASS: $name " "$out/$name.log"; then status=pass; fi
"$REACH" mark "$name" -status "$status"
cp "$WORK/logs/servers.log" "$out/$name.servers.log"
echo "$status" > "$out/$name.status"
"$RUN_DIR/down.sh" > /dev/null 2>&1 || true
