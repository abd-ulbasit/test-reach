#!/usr/bin/env bash
# Builds $SRC/dist/argocd (all servers and the CLI) and $SRC/dist/e2e.test.
# The tests call ../../dist/argocd from test/e2e, so the path cannot move.
# GCFLAGS defaults to what CI's cli-local uses. Set GCFLAGS= for an optimised build.
set -euo pipefail
. "$(dirname "$0")/env.sh"
export CGO_ENABLED=0
GCFLAGS=${GCFLAGS-all=-N -l}
cd "$SRC"
P=github.com/argoproj/argo-cd/v3/common
KV=$(go list -m -f '{{.Version}}' k8s.io/client-go)
LD="-X $P.version=$(cat VERSION) -X $P.gitCommit=$(git rev-parse HEAD) -X $P.gitTreeState=clean -X $P.buildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ) -X $P.kubectlVersion=$KV"
mkdir -p dist
go version
go build -gcflags="$GCFLAGS" -ldflags "$LD" -o dist/argocd ./cmd     # not stripped: no -s -w
go test -c -gcflags="$GCFLAGS" -o dist/e2e.test ./test/e2e
ls -l dist/argocd dist/e2e.test
