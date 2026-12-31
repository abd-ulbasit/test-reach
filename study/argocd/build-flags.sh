# The flags Argo CD is built with, for the servers that are recorded and for the snapshots. A
# recording counts only for the version that was described, so both must be the same build.
# Source it inside an Argo CD checkout.
#
# They are Argo CD's own (-N -l) without -cover. Commit and date are fixed, otherwise every
# version would differ everywhere. The version is the one Argo CD's code has when nobody sets
# it; its API server turns away clients under 1.4.0.
export CGO_ENABLED=0
common=github.com/argoproj/argo-cd/v3/common
kubectl=$(go list -m -f '{{.Version}}' k8s.io/client-go)
GCFLAGS='-gcflags=all=-N -l'
LDFLAGS="-X $common.version=99.99.99 -X $common.gitCommit=0 -X $common.gitTreeState=clean -X $common.buildDate=1970-01-01T00:00:00Z -X $common.kubectlVersion=$kubectl"
