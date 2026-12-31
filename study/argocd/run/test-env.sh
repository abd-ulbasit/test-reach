# Environment shared by servers and tests: CI job test-e2e plus Makefile targets
# start-e2e-local / test-e2e-local. Source after env.sh.
export KUBECONFIG="$WORK/kube/config"
export ARGOCD_E2E_DIR=/tmp/argo-e2e   # fixed: the test repo URLs contain this path
export ARGOCD_IN_CI=true
export ARGOCD_FAKE_IN_CLUSTER=true
export ARGOCD_E2E_K3S=true
export ARGOCD_E2E_APISERVER_PORT=8088
export ARGOCD_SERVER=127.0.0.1:8088
export ARGOCD_APPLICATION_NAMESPACES=argocd-e2e-external,argocd-e2e-external-2
export ARGOCD_APPLICATIONSET_CONTROLLER_ENABLE_PROGRESSIVE_SYNCS=true
export ARGOCD_CONFIG_DIR="$WORK/argocd-config"
export ARGOCD_GPG_ENABLED=true
export GRPC_ENABLE_TXT_SERVICE_CONFIG=false
export GODEBUG=tarinsecurepath=0,zipinsecurepath=0
export NO_PROXY='*'
