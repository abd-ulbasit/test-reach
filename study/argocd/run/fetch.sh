#!/usr/bin/env bash
# Clones Argo CD at the pinned commit into $SRC (no-op if $SRC is already a checkout).
set -euo pipefail
. "$(dirname "$0")/env.sh"
if [ ! -d "$SRC/.git" ]; then
  git init -q "$SRC"
  git -C "$SRC" remote add origin https://github.com/argoproj/argo-cd.git
  git -C "$SRC" fetch -q --depth 1 origin "$ARGOCD_COMMIT"
  git -C "$SRC" checkout -q FETCH_HEAD
fi
git -C "$SRC" log -1 --format='%H %cI %s'
