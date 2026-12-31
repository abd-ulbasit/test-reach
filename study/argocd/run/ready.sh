#!/usr/bin/env bash
# Waits until every server answers. Exit 1 after 180 s, or as soon as a server has ended, and
# says what is missing.
set -uo pipefail
. "$(dirname "$0")/env.sh"
# repo-server, commit-server, redis, sshd, git over http and https, registries, metrics of the
# controller, of the applicationset controller (and its probe) and of the notifications
PORTS="8081 8086 6379 2222 9080 9443 9444 5000 5001 8082 12345 12346 9001"
listening() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
stopped() { goreman run status 2>/dev/null | sed -n 's/^ //p'; }

missing() {
  local p code
  for p in $PORTS; do listening "$p" || echo "port $p is closed"; done
  code=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8088/healthz)
  [ "$code" = 200 ] || echo "the api server's /healthz answers $code"
  stopped | sed 's/$/ has ended/'
}

dead=0
while [ $SECONDS -lt 180 ]; do
  what=$(missing)
  if [ -z "$what" ]; then echo "ready after ${SECONDS}s"; exit 0; fi
  # A server that ended does not come back: do not wait for the limit.
  if [ -n "$(stopped)" ]; then dead=$((dead + 1)); else dead=0; fi
  [ "$dead" -lt 5 ] || break
  sleep 2
done
echo "not ready after ${SECONDS}s:"; echo "$what"
for name in $(stopped); do echo "=== last lines of $name"; grep -a " $name " "$WORK/logs/servers.log" | tail -15; done
exit 1
