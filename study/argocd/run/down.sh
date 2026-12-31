#!/usr/bin/env bash
# Stops all servers started by up.sh and the processes tests leave behind.
set -euo pipefail
[ "${CLEAN:-}" = 1 ] || exec sudo env -i $("$(dirname "$0")/start-env.sh") bash "$(realpath "$0")" "$@"
. "$(dirname "$0")/env.sh"
goreman run stop-all 2>/dev/null || true
if [ -f "$WORK/goreman.pid" ]; then
  kill "$(cat "$WORK/goreman.pid")" 2>/dev/null || true
  rm -f "$WORK/goreman.pid"
fi
pkill -f -- '--config-dir-path' || true   # cmp servers spawned by custom tool tests
pkill gpg-agent || true
for _ in $(seq 1 30); do (exec 3<>/dev/tcp/127.0.0.1/8088) 2>/dev/null || exit 0; sleep 1; done
echo "port 8088 still open after 30 s" >&2; exit 1
