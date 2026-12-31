# Files that come from other projects

| File | From | Licence | Changed? |
|---|---|---|---|
| `internal/objects/builtin.go` | [`cmd/internal/goobj/builtinlist.go`](https://github.com/golang/go/blob/go1.27.5/src/cmd/internal/goobj/builtinlist.go) of Go 1.26.12 and 1.27.5 | BSD 3-clause, text in `internal/objects/LICENSE-go` | Only the names and ABI numbers, in another form |
| `study/argocd/run/Procfile` | [`Procfile`](https://github.com/argoproj/argo-cd/blob/6a942ce03a2852b6a7e6e5bee19d1523464dcc43/Procfile) of Argo CD | Apache 2.0, the same text as [LICENSE](LICENSE) | Yes: ready-made programs, other paths, no Dex, no web page |
| `study/argocd/run/manifests/placementdecisions.crd.yaml` | [open-cluster-management/api](https://github.com/open-cluster-management/api/blob/a6845f2ebcb186ec26b832f60c988537a58f3859/cluster/v1alpha1/0000_04_clusters.open-cluster-management.io_placementdecisions.crd.yaml) | Apache 2.0, the same text as [LICENSE](LICENSE) | No |

The scripts and variables in `study/argocd/run` follow Argo CD's own `Makefile` and its workflow `ci-build.yaml`.
