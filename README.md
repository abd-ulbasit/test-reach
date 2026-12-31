# test-reach

**Status: an experiment, two weeks at most. Nothing here is ready to use.** The question is whether it is worth building at all, and [docs/DESIGN.md](docs/DESIGN.md) says when to stop.

`reach` watches what each end-to-end test makes real Go servers run and read. For a change, it then says which tests that change can reach. The others could be skipped.

The hard part is not skipping much. It is never skipping a test that would have failed. So the rule is: skip only if every difference between the two versions is accounted for. Anything unknown means the test runs.

## What is here

| Part | What it does | State |
|---|---|---|
| `internal/rule` | Decides, one row per kind of difference | Written. About 110 cases, and a check that breaks the rule in 307 small ways: 306 noticed, 1 harmless with its reason ([output](results/mutation-rule.txt)) |
| `internal/objects`, `internal/snap` | Describe one version of a project, down to each function, variable, file and link | Being written |
| `internal/trace` | Runs programs with a trap at every function and logs files, folders, links, programs, environment and servers (Linux) | Being written |
| `bench` | Plants changes, some made to fool the rule, and counts wrong skips | Being written |
| `study/argocd` | The newest 100 Argo CD commits that its own CI tests, and the settings for them | Chosen before any result. See the dates of the commits |
| `study/argocd/run`, `study/etcd` | Scripts that run and record the end-to-end tests of Argo CD and etcd | Written, never run |

## What is not tested

- Nobody has reviewed the recorder, the snapshots or the benchmark yet.
- The benchmark has run against a stand-in for `reach`, not against `reach` itself.
- The scripts for Argo CD and etcd have passed a syntax check and nothing else.
- Nothing has run on x86 yet. The recorder was tried on ARM.

## What is not known yet

- How much testing time could be saved on a real project. No result exists.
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
