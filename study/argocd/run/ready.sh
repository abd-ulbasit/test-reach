#!/usr/bin/env bash
# Waits until every server answers. Exit 1 (with the server log tail) after 180 s.
set -euo pipefail
. "$(dirname "$0")/env.sh"
listening() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
# repo-server, commit-server, redis, sshd, git over https, registries, controller/appset/notification metrics
PORTS="6379 8081 8086 2222 9080 9443 9444 5000 5001 8082 12345 9001"
for _ in $(seq 1 90); do
  miss=""
  for p in $PORTS; do listening "$p" || miss="$miss $p"; done
  if [ -z "$miss" ] && curl -sf http://127.0.0.1:8088/healthz >/dev/null &&
     curl -sf http://127.0.0.1:12346/healthz >/dev/null && ! goreman run status | grep -q '^ '; then
    echo "ready after ${SECONDS}s"; goreman run status; exit 0
  fi
  sleep 2
done
echo "not ready; closed ports:$miss"; goreman run status || true; tail -60 "$WORK/logs/servers.log"; exit 1
