Recordings of Argo CD with the frozen recorder (`303e815`), on GitHub's ARM machines, 31 December 2026 and 1 January 2027 (UTC).

| File | Run | Version | Tests |
|---|---|---|---|
| `slice-newest.tsv` | 53056228688 | `6a942ce0`, the newest of the first set | 55, twice |
| `slice-older.tsv` | 53056240426 | `ff77e394`, the 51st of the first set | 55, twice |
| `all-second-set.tsv` | 53059493059 | `804a02b4`, the newest of the second set | 564, twice |

`seconds` has the start of the servers in it. Three tests skip themselves. None failed.

`warnings-all-second-set.tsv` lists what the recorder warned about in the 1,128 recordings of all tests, and how many processes it saw start. The fault repaired in `303e815` (a program that stays stopped because its parent is killed) would show there as "its parent was killed" or "never reported by its parent". Neither is in it, in about 370,000 processes. Nor in the 220 small recordings. So for Argo CD the fault can be taken as rare. The recordings made before the repair could not say whether it happened to them.
