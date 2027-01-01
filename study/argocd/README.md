# The Argo CD study

What could be skipped of Argo CD's end-to-end tests on real commits, and does the rule miss planted bugs?
The answers are in [REPORT.md](../../REPORT.md). This page says how to get them again.

Everything runs on GitHub's free ARM machines, started by hand with `gh workflow run`. Each run keeps its raw
output for 30 days. What the report needs is saved in [results/argocd](../../results/argocd).

| Step | Command | Time |
|---|---|---|
| 1. Pick the commits | `study/argocd/select.py`, done once before any result: `commits.tsv` (first set), `commits-2.tsv` (second set) | |
| 2. Record every test twice | `gh workflow run argocd-record.yml -f commits=commits-2.tsv -f list=all-tests-2.tsv -f 'parts=[1,2,3,4]' -f of=4 -f 'orders=["same","7"]'` | 8 jobs of 66 minutes |
| 3. Describe every version | `gh workflow run argocd-snapshots.yml -f commits=commits-2.tsv` | 8 jobs of 22 minutes |
| 4. Ask the rule about every commit | `gh workflow run argocd-replay.yml -f commits=commits-2.tsv -f recordings=RUN -f snapshots=RUN -f times=results/argocd/times-all-2.tsv -f 'shards=[1,2,3]' -f shards_of=3` | 24 jobs of 11 to 16 minutes |
| 5. Add up | `study/argocd/sum.py --whole study/argocd/commits-2.tsv results/argocd/times-all-2.tsv FOLDER...`, one folder for each job of step 4 | |
| 6. Plant bugs and run the tests for real | `gh workflow run argocd-bugs.yml` (settings in `plant-run.env`) | 8 jobs of about 95 minutes |

Checks of the numbers: `older.py` holds the answers against recordings of older versions, and `agree.py` holds the
two recordings against each other.

## What the steps take for granted

- Each test gets servers of its own, Redis included, and a source folder that is put back to its commit
  ([record-one.sh](run/record-one.sh)). Argo CD's own CI does not do that. The Kubernetes cluster stays the same one
  for all tests of a job.
- [settings.json](settings.json) lists every exception with its reason. The report gives the number without them too.
- All versions run on one machine image with the same tools.
- The times are from one run of all tests without the recorder (`results/argocd/times-all-2.tsv`), 44 minutes in all. The
  start of the servers is not in them. It takes 14.8 seconds for each test
  ([measured](../../results/argocd/baseline-arm/server-start.txt)), three times as long as an average test. `net.py` says
  what is left of the saving when that is counted.
- The recordings are of the newest version, and tests read test files that older versions do not have. `later_files.py` says how
  much of a replay is lost by that. It was written after the result of the second set.
