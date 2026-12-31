#!/usr/bin/env bash
# Prepares the cluster objects and starts every server under goreman. Returns when all are ready.
#   up.sh      background; stop with down.sh
#   up.sh -f   foreground: goreman and the servers are children of this shell (for a tracer)
set -euo pipefail
[ "${CLEAN:-}" = 1 ] || exec sudo env -i $("$(dirname "$0")/start-env.sh") bash "$(realpath "$0")" "$@"
. "$(dirname "$0")/env.sh"
. "$RUN_DIR/test-env.sh"
cd "$SRC"

# git server credentials, as test/fixture/testrepos/Procfile does
mkdir -p /root/.ssh /run/sshd
install -m 600 test/fixture/testrepos/id_rsa.pub /root/.ssh/authorized_keys
cp test/fixture/testrepos/ssh_host_*_key test/fixture/testrepos/ssh_host_*_key.pub /etc/ssh/
chmod 600 /etc/ssh/ssh_host_*_key

for n in argocd-e2e argocd-e2e-external argocd-e2e-external-2; do kubectl create ns "$n" 2>/dev/null || true; done
kubectl config set-context --current --namespace=argocd-e2e
kustomize build test/manifests/base | kubectl apply --server-side --force-conflicts -f -
kubectl apply -f "$RUN_DIR/manifests/placementdecisions.crd.yaml"
kubectl wait --for=condition=Established --timeout=60s crd/applications.argoproj.io crd/applicationsets.argoproj.io \
  crd/appprojects.argoproj.io crd/placementdecisions.cluster.open-cluster-management.io

rm -rf /tmp/argo-e2e /tmp/argocd-e2e-env
mkdir -p /tmp/argo-e2e/app/config/{gpg/keys,gpg/source,plugin,tls,ssh}
chmod 0700 /tmp/argo-e2e/app/config/{gpg/keys,gpg/source,plugin}

rm -rf "${WORK:?}/registry"
printf 'version: 0.1\nlog: {level: info}\nstorage:\n  filesystem: {rootdirectory: %s}\nhttp: {addr: ":5000", secret: e2e}\n' \
  "$WORK/registry/open" > "$WORK/registry.yml"
printf 'version: 0.1\nlog: {level: info}\nstorage:\n  filesystem: {rootdirectory: %s}\nauth:\n  htpasswd: {realm: localhost, path: %s}\nhttp: {addr: ":5001", secret: e2e}\n' \
  "$WORK/registry/authed" "$SRC/test/fixture/testrepos/.oci-htpasswd" > "$WORK/registry-auth.yml"

# server-only variables (Makefile start-e2e-local)
export ARGOCD_SSH_DATA_PATH=/tmp/argo-e2e/app/config/ssh
export ARGOCD_TLS_DATA_PATH=/tmp/argo-e2e/app/config/tls
export ARGOCD_GPG_DATA_PATH=/tmp/argo-e2e/app/config/gpg/source
export ARGOCD_GNUPGHOME=/tmp/argo-e2e/app/config/gpg/keys
export ARGOCD_PLUGINCONFIGFILEPATH=/tmp/argo-e2e/app/config/plugin
export ARGOCD_PLUGINSOCKFILEPATH=/tmp/argo-e2e/app/config/plugin
export ARGOCD_E2E_DISABLE_AUTH=false
export ARGOCD_ZJWT_FEATURE_FLAG=always
export ARGOCD_APPLICATIONSET_CONTROLLER_NAMESPACES=$ARGOCD_APPLICATION_NAMESPACES
export ARGOCD_APPLICATIONSET_CONTROLLER_TOKENREF_STRICT_MODE=true
export ARGOCD_APPLICATIONSET_CONTROLLER_ALLOWED_SCM_PROVIDERS=http://127.0.0.1:8341,http://127.0.0.1:8342,http://127.0.0.1:8343,http://127.0.0.1:8344
export ARGOCD_E2E_TEST=true
export ARGOCD_HYDRATOR_ENABLED=true
export ARGOCD_WEBHOOK_ALLOW_UNAUTHENTICATED=true
export ARGOCD_CLUSTER_CACHE_EVENTS_PROCESSING_INTERVAL=1ms
export ARGOCD_OTLP_ADDRESS=127.0.0.1:4327
export ARGOCD_SERVER_OTLP_SAMPLE_RATIO=0
export ARGOCD_REPO_SERVER_OTLP_SAMPLE_RATIO=0
export ARGOCD_APPLICATION_CONTROLLER_OTLP_SAMPLE_RATIO=0
export ARGOCD_CMP_SERVER_OTLP_SAMPLE_RATIO=0
export FORCE_LOG_COLORS=0

if [ "${1:-}" = -f ]; then exec goreman -f "$RUN_DIR/Procfile" -basedir "$SRC" start; fi
setsid nohup goreman -f "$RUN_DIR/Procfile" -basedir "$SRC" start > "$WORK/logs/servers.log" 2>&1 < /dev/null &
echo $! > "$WORK/goreman.pid"
"$RUN_DIR/ready.sh"
