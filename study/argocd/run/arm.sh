#!/usr/bin/env bash
# Puts armed copies in the place of the two programs that build.sh made. The tests call
# ../../dist/argocd, so the path cannot change. The originals stay in dist-plain.
set -euo pipefail
. "$(dirname "$0")/env.sh"
: "${REACH:?path of the reach program}"
mkdir -p "$SRC/dist-plain"
for p in argocd e2e.test; do
  mv "$SRC/dist/$p" "$SRC/dist-plain/$p"
  "$REACH" arm "$SRC/dist-plain/$p" -o "$SRC/dist/$p"
done
