# A rehearsal with recordings that were not clean

All 564 tests of Argo CD `804a02b4`, recorded in run 53059493059, asked about the 12
oldest commits of the **first** set (run 53067407201). It is not a result. It is kept because it shows a fault.

The two recordings refused 26.8% of each other's skips, and the limit of stop rule 2 is 5%. Nearly all
of it is one file, `test/e2e/testdata/helm-oci-with-dependencies/Chart.lock`. Some tests build Helm charts
inside the source tree and leave files there, and every later test in the same job copied them.
`study/argocd/run/clean-tree.sh` now puts the tree back before each test, and all tests were recorded again.
