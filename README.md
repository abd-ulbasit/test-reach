# test-reach

**Status: an experiment, finished on 1 January 2027. The answer is no: for Argo CD it does not save enough, so the full tool is not built.** The question, the numbers and what was not tested are in [REPORT.md](REPORT.md). The plan with its stop rules, written before the results, is in [docs/DESIGN.md](docs/DESIGN.md).

`reach` watches what each end-to-end test makes real Go servers run and read. For a change, it then says which tests that change can reach. The others could be skipped.

The hard part is not skipping much. It is never skipping a test that would have failed. So the rule is: skip only if every difference between the two versions is accounted for. Anything unknown means the test runs.

## What is here

| Part | What it does | State |
|---|---|---|
| `internal/rule` | Decides, one row per kind of difference | Works. Three independent reviews found holes, all repaired, each with a test |
| `internal/objects`, `internal/snap` | Describe one version of a project, down to each function, variable, file and link | Work, on ARM and x86. Tried on etcd and Argo CD |
| `internal/trace` | Runs programs with a trap at every function and logs files, folders, links, programs, environment and servers (Linux) | Works, on ARM and x86. An independent review found 29 ways to miss an input without saying so. 25 are repaired, the others are in the design. A second one found that files read through a hard link were missed; repaired, and renamed files too. On 1 January a test of etcd showed that a program could stay stopped for ever, without a warning, if its parent was killed while starting it; repaired. The numbers for Argo CD are from after that repair, those for etcd from before it |
| `bench` | Plants changes, some made to fool the rule, and counts wrong skips. In a toy, in Helm and in Argo CD | Works. [All rounds](results/bench/README.md) |
| `study/argocd` | Two sets of 100 Argo CD commits that its own CI tests, and the settings for them | Each set was chosen before any result for it. The settings were changed after the first result |
| `study/argocd/run`, `study/etcd` | Scripts that run and record the end-to-end tests of Argo CD and etcd | Work on GitHub's ARM machines |

`scripts/mutate.go` changes the deciding code in 820 small ways ([output](results/mutation.txt)). Each change must make a test fail or be on a [short list](scripts/mutate-allowed.txt) with its reason.

## The results in short

- **Argo CD, 100 commits that were untouched before: 1.9% of the test time could be skipped.** 25% was needed to go on. This number alone proves little: because of how it was measured, it could not have been more than 17.2% (19.5% for a tool that skips every test it could). That was seen only after the result. With exactly these reasons left out it is 18.1%. That is not enough either, but it was worked out afterwards and can be too high or too low.
- The first 100 commits, on which the tool was repaired: 21.4%. With fresh servers for every test, which the tool needs, 13.2% is left.
- **Go's own test cache, which costs nothing, could skip more on the second set:** up to 25.0 to 32.0%. On the first set it is up to 14.0 to 17.0%.
- **No planted bug was wrongly skipped by the final version.** In Argo CD itself only 5 planted changes could have shown one, so the true share can still be up to 45% there. In a toy project it is 0 of 150, up to 2.0% (one-sided, 95%).
- etcd, for practice: 29.2% over 39 commits. Go's own cache: 28.2 to 32.7%.

## What is not tested

- Recording Argo CD or etcd on x86. Argo CD's own CI runs on x86, these measurements are from ARM.
- Real bugs from a project's history. All bugs were planted, one place at a time.
- C code, vendored modules and submodules. Go workspaces work, but a changed `go.sum` in one runs everything.
- The known gaps are listed in the [design](docs/DESIGN.md#known-gaps-stated-in-every-report).

**Do not publish recordings made with secrets in the environment.** A recording holds the SHA-256 of the values of environment variables, without salt. A weak secret can be guessed from that.

## Run it

Needs Go 1.27.5. The recorder and the benchmark need Linux with ptrace.

```
make check   # everything a change needs
make bench   # the safety test, short version
```

## Earlier work

Choosing tests by what they used is an old idea: [Ekstazi](https://doi.org/10.1145/2771783.2771784) does it for Java by files, and commercial tools such as SeaLights and Datadog's Test Impact Analysis do it by coverage. I did not find a free tool that does the whole job (31 December 2026): the four I ran on a toy project all skipped the server test when the server was built before the tests. What was compared, how, and what could not be checked is in [docs/RIVALS.md](docs/RIVALS.md).

Files that come from other projects are listed in [THIRD_PARTY.md](THIRD_PARTY.md).

## Who wrote this

The code and the texts are written by an AI (Claude), under the direction of the repository's owner, who decides what gets built.

The history was cleaned once, on 31 December 2026, before anything was public: licence notices were added, a reference to a private folder was taken out, and so was the co-author line in each commit message. The dates of the commits are the original ones.

Apache License 2.0, see [LICENSE](LICENSE).
