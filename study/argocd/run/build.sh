#!/usr/bin/env bash
# Builds $SRC/dist/argocd (all servers and the CLI) and $SRC/dist/e2e.test.
# The tests call ../../dist/argocd from test/e2e, so the path cannot move.
set -euo pipefail
. "$(dirname "$0")/env.sh"
cd "$SRC"
. "$RUN_DIR/../build-flags.sh"
mkdir -p dist
go version
go build -trimpath -buildvcs=false "$GCFLAGS" -ldflags "$LDFLAGS" -o dist/argocd ./cmd
go test -c -trimpath -buildvcs=false "$GCFLAGS" -ldflags "$LDFLAGS" -o dist/e2e.test ./test/e2e
sha256sum dist/argocd dist/e2e.test
