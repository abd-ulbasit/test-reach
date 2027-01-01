#!/usr/bin/env bash
# Records one test with servers that are started for it alone. A value that an earlier test made
# a server load would otherwise be missing from the record (see docs/DESIGN.md).
#
#   record-one.sh TEST OUT_DIR      the recording goes to OUT_DIR/TEST (OUT_DIR: absolute)
#
# With a third argument this is the command that runs under the recorder.
set -euo pipefail
[ "${CLEAN:-}" = 1 ] || exec sudo env -i $("$(dirname "$0")/start-env.sh") bash "$(realpath "$0")" "$@"
. "$(dirname "$0")/env.sh"
: "${REACH:?path of the reach program}"
name=$1 out=$2
if [ -z "${3:-}" ]; then
  "$RUN_DIR/down.sh" > /dev/null 2>&1 || true
  mkdir -p "$out"
  "$RUN_DIR/clean-tree.sh" "$SRC" > "$out/$name.left-behind"
  [ -s "$out/$name.left-behind" ] || rm "$out/$name.left-behind"
  # A clean start: env.sh has set variables here that the command will set for itself.
  exec env -i $("$RUN_DIR/start-env.sh") "$REACH" record -o "$out/$name" -C "$SRC" -ignore "$WORK/logs" -ignore "$out" -- bash "$RUN_DIR/record-one.sh" "$name" "$out" inside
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
