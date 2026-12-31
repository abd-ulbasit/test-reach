#!/usr/bin/env bash
# Waits until every server answers. Exit 1 (with the server log tail) after 180 s.
set -euo pipefail
. "$(dirname "$0")/env.sh"
listening() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
# repo-server, commit-server, redis, sshd, git over https, registries, controller/appset/notification metrics
stopped() { goreman run status 2>/dev/null | grep '^ '; }
dead=0
PORTS="6379 8081 8086 2222 9080 9443 9444 5000 5001 8082 12345 9001"
for _ in $(seq 1 90); do
  miss=""
  for p in $PORTS; do listening "$p" || miss="$miss $p"; done
  if [ -z "$miss" ] && curl -sf http://127.0.0.1:8088/healthz >/dev/null &&
     curl -sf http://127.0.0.1:12346/healthz >/dev/null && ! stopped > /dev/null; then
    echo "ready after ${SECONDS}s"; goreman run status; exit 0
  fi
  # A server that ended does not come back: say which one and why, do not wait for the limit.
  if stopped > /dev/null; then dead=$((dead + 1)); else dead=0; fi
  if [ "$dead" -ge 5 ]; then break; fi
  sleep 2
done
stopped | tr -d ' ' | while read -r name; do echo "=== $name ended"; grep -a " $name " "$WORK/logs/servers.log" | tail -15; done
echo "not ready; closed ports:$miss"; goreman run status || true; tail -60 "$WORK/logs/servers.log"; exit 1
