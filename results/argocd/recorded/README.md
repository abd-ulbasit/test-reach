Recordings of Argo CD with the frozen recorder (`303e815`), on GitHub's ARM machines, 31 December 2026 and 1 January 2027 (UTC).

| File | Run | Version | Tests |
|---|---|---|---|
| `slice-newest.tsv` | 53056228688 | `6a942ce0`, the newest of the first set | 55, twice |
| `slice-older.tsv` | 53056240426 | `ff77e394`, the 51st of the first set | 55, twice |
| `all-second-set.tsv` | 53059493059 | `804a02b4`, the newest of the second set | 564, twice |
| `all-second-set-clean.tsv` | 53071065094, 53071127249, 53071202219, 53072682161 | the same, with the source tree put back before each test. **These are the ones that decide** | 564, twice |

`seconds` has the start of the servers in it. Three tests skip themselves. None failed.

`warnings-all-second-set.tsv` lists what the recorder warned about in the 1,128 recordings of all tests, and how many processes it saw start. The fault repaired in `303e815` (a program that stays stopped because its parent is killed) would show there as "its parent was killed" or "never reported by its parent". Neither is in it, in about 370,000 processes. Nor in the 220 small recordings. So for Argo CD the fault can be taken as rare. The recordings made before the repair could not say whether it happened to them.

`warnings-all-second-set-clean.tsv` is the same list for the recordings that decide: again 1,122 passes, three tests that skip themselves, no failure, about 369,000 processes, and neither of the two warnings of that fault. Its last lines name what an earlier test had left in the source tree and what was removed: one Helm lock file, in four of the eight jobs. What a test leaves outside the source tree, such as the clones in `/tmp/_argocd-repo`, was not removed.
