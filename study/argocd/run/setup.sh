#!/usr/bin/env bash
# Installs system packages, tools and k3s on a throwaway ubuntu-24.04(-arm) runner.
# It changes the machine (apt, /etc/ssh, system git config, k3s). Do not run on a workstation.
set -euo pipefail
[ "$(id -u)" = 0 ] || exec sudo -E env "PATH=$PATH" "HOME=$HOME" bash "$0" "$@"
. "$(dirname "$0")/env.sh"
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends openssh-server nginx fcgiwrap gpg gpg-agent redis-server jq curl git
# Ubuntu starts these on install; we run our own copies.
systemctl disable --now redis-server nginx fcgiwrap.socket fcgiwrap || true

# helm, kustomize, git-lfs and oras at the versions and checksums of hack/tool-versions.sh
for p in helm kustomize git-lfs oras; do
  (cd "$SRC" && BIN="$BIN" INSTALL_SUDO= ./hack/install.sh "$p")
done
GOBIN="$BIN" go install github.com/mattn/goreman@v0.3.17

# Argo CD's image has these two on the path. As links, a change to them is seen in the source tree.
ln -sf "$SRC/hack/gpg-wrapper.sh" "$SRC/hack/git-verify-wrapper.sh" /usr/local/bin/

# the registry binary, from the image CI's test container uses
REG=registry:3.1@sha256:85347ed2ecde64161c7a4788a4d7d3dcc9d6f86f7be95834022e3c6a423a945a
cid=$(docker create "$REG"); docker cp "$cid:/bin/registry" "$BIN/registry"; docker rm "$cid" >/dev/null

curl -sfL https://get.k3s.io | INSTALL_K3S_VERSION="$K3S_VERSION" INSTALL_K3S_EXEC="--vmodule=garbagecollector=5" sh -
mkdir -p "$WORK/kube"
for i in $(seq 1 60); do [ -s /etc/rancher/k3s/k3s.yaml ] && break; sleep 2; done
install -m 600 /etc/rancher/k3s/k3s.yaml "$WORK/kube/config"
export KUBECONFIG="$WORK/kube/config"
for i in $(seq 1 60); do [ -n "$(kubectl get nodes -o name 2>/dev/null)" ] && break; sleep 2; done
kubectl wait --for=condition=Ready node --all --timeout=180s

git config --system user.name "John Doe"
git config --system user.email john.doe@example.com
git config --system --add safe.directory '*'
mkdir -p /run/sshd
{ redis-server --version; helm version --short; kustomize version; git lfs version; oras version; git --version; kubectl version; "$BIN/registry" --version; } | tee "$WORK/logs/versions.txt"
