#!/usr/bin/env bash
# Puts armed copies in the place of the two programs that build.sh made. The tests call
# ../../dist/argocd, so the path cannot change. The originals
# stay outside the checkout, or git would call it changed.
set -euo pipefail
. "$(dirname "$0")/env.sh"
: "${REACH:?path of the reach program}"
mkdir -p "$WORK/plain"
for p in argocd e2e.test; do
  mv "$SRC/dist/$p" "$WORK/plain/$p"
  "$REACH" arm "$WORK/plain/$p" -o "$SRC/dist/$p"
done
