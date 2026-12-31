# Sourced by every script here. Override WORK, SRC or BIN from the environment.
#   WORK  scratch space: kubeconfig, logs, caches, server state   (default: $HOME/argocd-e2e-work)
#   SRC   Argo CD checkout; binaries land in $SRC/dist            (default: $WORK/argo-cd)
#   BIN   helm, kustomize, git-lfs, goreman, registry             (default: $WORK/bin)
RUN_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
: "${WORK:=$HOME/argocd-e2e-work}"
: "${SRC:=$WORK/argo-cd}"
: "${BIN:=$WORK/bin}"
: "${ARGOCD_COMMIT:=6a942ce03a2852b6a7e6e5bee19d1523464dcc43}"
: "${K3S_VERSION:=v1.37.3+k3s1}"
mkdir -p "$WORK/logs" "$BIN"
export RUN_DIR WORK SRC BIN ARGOCD_COMMIT K3S_VERSION
export PATH="$BIN:$SRC/dist:$PATH"
export GOCACHE="${GOCACHE:-$WORK/gocache}"
export GOMODCACHE="${GOMODCACHE:-$WORK/gomod}"
