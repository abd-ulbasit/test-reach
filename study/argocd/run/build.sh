#!/usr/bin/env bash
# Builds $SRC/dist/argocd (all servers and the CLI) and $SRC/dist/e2e.test.
# The tests call ../../dist/argocd from test/e2e, so the path cannot move.
# The flags are Argo CD's own (-N -l) plus the ones that ../snapshots.sh uses: a recording only
# counts for the version that was described, and that needs the same build.
set -euo pipefail
. "$(dirname "$0")/env.sh"
export CGO_ENABLED=0
cd "$SRC"
P=github.com/argoproj/argo-cd/v3/common
KV=$(go list -m -f '{{.Version}}' k8s.io/client-go)
LD="-X $P.version=0.0.0 -X $P.gitCommit=0 -X $P.gitTreeState=clean -X $P.buildDate=1970-01-01T00:00:00Z -X $P.kubectlVersion=$KV"
FLAGS=(-trimpath -buildvcs=false "-gcflags=all=-N -l" -ldflags "$LD")
mkdir -p dist
go version
go build "${FLAGS[@]}" -o dist/argocd ./cmd
go test -c "${FLAGS[@]}" -o dist/e2e.test ./test/e2e
ls -l dist/argocd dist/e2e.test
