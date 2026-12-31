# test-reach

**Status: an experiment, two weeks at most. Nothing here is ready to use.** The question is whether it is worth building at all, and [docs/DESIGN.md](docs/DESIGN.md) says when to stop.

`reach` watches what each end-to-end test makes real Go servers run and read. For a change, it then says which tests that change can reach. The others could be skipped.

The hard part is not skipping much. It is never skipping a test that would have failed. So the rule is: skip only if every difference between the two versions is accounted for. Anything unknown means the test runs.

## What is here

| Part | What it does | State |
|---|---|---|
| `internal/rule` | Decides, one row per kind of difference | Works. Three independent reviews found holes, all repaired, each with a test |
| `internal/objects`, `internal/snap` | Describe one version of a project, down to each function, variable, file and link | Work, on ARM and x86. Tried on etcd and Argo CD |
| `internal/trace` | Runs programs with a trap at every function and logs files, folders, links, programs, environment and servers (Linux) | Works, on ARM and x86. An independent review found 29 ways to miss an input without saying so. 25 are repaired, the others are in the design. A second one found that files read through a hard link were missed; repaired, and renamed files too. On 1 January a test of etcd showed that a program could stay stopped for ever, without a warning, if its parent was killed while starting it; repaired. **All recordings behind the numbers below are from before that repair** |
| `bench` | Plants changes, some made to fool the rule, and counts wrong skips | Works. First short round done, see below. A review found that one trap could not fail and that some mistakes in it went unnoticed; repaired ([shown to work](results/bench/strict-trap.txt)), and the numbers below are from before |
| `study/argocd` | Two sets of 100 Argo CD commits that its own CI tests, and the settings for them | Each set was chosen before any result for it. The settings were changed after the first result |
| `study/argocd/run`, `study/etcd` | Scripts that run and record the end-to-end tests of Argo CD and etcd | Work on GitHub's ARM machines |

`scripts/mutate.go` changes the deciding code in 799 small ways ([output](results/mutation.txt)). Each change must make a test fail or be on a [short list](scripts/mutate-allowed.txt) with its reason.

## Results so far

- **Argo CD, third try: 21.6% of the test time could be skipped, over the same 100 commits** ([result](results/argocd/replay-3/summary.txt)). That is below the 25% under which the design says "stop and publish". It is not the deciding number, see the second set below. What belongs next to it:
  - It holds only if every test gets servers of its own. **For a CI that shares servers between tests, as Argo CD's does, it is 0%.**
  - It holds only with the exceptions declared below. If programs that read their own file count, it is 4.7%. Without any exception it is 0%, because every test talks to a Kubernetes API that is not recorded.
  - Go's own cache, which keeps the result of a whole test program, would come to at most 17.0%. It would also be wrong whenever only a server changed.
  - The recordings are of the newest commit, and the older ones are estimated from it. The estimate can be off in both directions. It is going to be checked with recordings of two older versions.
  - Skips from one recording that the other one would have refused: 2.7%. The limit in the design is 5%.
- **First try: 0% of the test time could be skipped, on all 100 commits** ([result](results/argocd/replay-1/summary.txt)). As in the other tries, this was with 55 of Argo CD's end-to-end tests, recorded on ARM. Go's own test cache would have skipped at most 17%. The cause was in this tool, not in the commits: some reasons hit every test in every commit, and they were false. For example, every Go program looks at its own module list when it starts, and that counted as "used the module list". What was changed because of it:
  - The rule no longer counts that look ([319d5ce](https://github.com/abd-ulbasit/test-reach/commit/319d5ce)).
  - Four harmless looks and six servers outside the recording were declared as exceptions, each with its reason ([settings](study/argocd/settings.json)). **They were written after the 0% was known.** So later numbers are given with and without them.
- **Second try, stopped early: 0% again, on the 13 commits that were done** ([result](results/argocd/replay-2-part/summary.txt)). One reason was left that hits every test: Argo CD's programs open their own program file when they start. It is Google's protobuf library, in every Go program around Kubernetes. It hashes the program and lets the hash decide about a random space in its text output, so that nobody relies on it. This is now declared as an exception too, and the design lists it as a known gap.
- Because the tool is being repaired on these 100 commits, they can no longer judge it fairly. **A second set of 100 commits** ([list](study/argocd/commits-2.tsv)) was picked by the same rule before any result for it existed. It is run once, at the very end, and it decides.
- **Planted changes, short round** ([report](results/bench/quick-round1/report.txt)): 40 random changes in a toy project, 32 broke a test, none was missed. With so few, the true share of misses can still be up to 8.9%. Of 79 traps made by hand, 71 broke a test and **one was missed**: a test left something behind in a shared server and that broke a later test. Because of it there is a new rule: tests that share a server run together or not at all, unless the settings say, with a reason, that each test has servers of its own. That costs a lot: a CI that shares servers between tests can then only skip a whole job. The new rule is not measured yet.
- **etcd, for practice: 29.2% over the 39 commits that change code or libraries** ([study](study/etcd/README.md)). Go's own cache would reach at most 32.7% there. All 11 commits with library changes run everything. Without the declared exceptions it is 0.1%. No bug was planted in etcd, so this says nothing about wrong skips.
- **Two recordings of 55 Argo CD tests** ([report](results/argocd/slice-arm-2/agree.txt)): for a middle test, 0.7% of the functions show up in only one of the two. The worst test has 3.9%.

## What is not tested

- How far off the estimate for older commits is. See above.
- Planted changes in a large project. So far they were made only in a toy project.
- Recording Argo CD or etcd on x86. Argo CD's own CI runs on x86, these measurements are from ARM.
- C code, vendored modules, workspaces and submodules.

**Do not publish recordings made with secrets in the environment.** A recording holds the SHA-256 of the values of environment variables, without salt. A weak secret can be guessed from that.

## What is not known yet

- How much testing time could be saved on a real project, measured on commits that nobody has looked at. So far there is the 21.6% above, from commits on which the tool was repaired.
- Whether the rule misses anything on a real project. When there is a number, it comes with an upper limit. It will never be "zero risk".
- Known gaps are listed in the design.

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
