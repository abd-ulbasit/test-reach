# Report

1 January 2027. Every number comes from a raw file in this repository. Two fresh AI reviewers checked it: one recomputed the numbers from the raw files, the other read the first page again after the corrections. No person has checked it.

## The question

An end-to-end test starts real servers and takes long. Most changes touch only a part of them. Can a tool watch what each test makes real Go servers run and read, and then say for a change which tests it cannot reach? It must never skip a test that would have failed. And it must save enough to be worth it.

## The answer

**No, by the rule that was set beforehand. For Argo CD the tool skips too little, and the full tool is not built.** It was tried on two sets of 100 real commits. The second set, which nobody had looked at before, decides. There 1.87% of the test time could be skipped, and 0.11% on library updates. 25% was needed.

**But this number alone does not prove it. The replay could have shown 17.2% at most,** or 19.5% for a tool that skips every test it could. So the test that was to decide could not have passed its own limit. I saw this only after the result.

- The recordings are of the newest version. On 81 of the 100 commits (the 20th newest and all older ones) 551 of the 564 tests had read test files that were added only later. The rule can not account for such a file, so those tests run.
- Two commits with the same title show it. "Refresh e2e shard weights" skips 88.6% on the 4th newest commit and 0.5% on the 57th newest. The later files are the only reason for the difference.
- In daily use, with a recording of the version right before, this would not come up. In the first set it occurs on no commit.

**What the "stop" rests on, the strongest first:**

1. The rule as it was written: under 25%, stop and publish. No second try.
2. 18.1%, also 18.4% for library updates alone: what is left when exactly these reasons are taken out, test by test ([numbers](results/argocd/second-set/later-files.txt), [script](study/argocd/later_files.py)). This was worked out after the result, so it is weaker than a number announced before. It can be too low or too high, because the recordings are old in other ways too. With the fresh servers that the tool needs, 7.6% is left of it.
   On the 19 newest commits, which the effect does not touch, 9.3% was measured: 35.4% on 5 code commits and nothing on 14 library updates.
3. 21.4% in the first set. But the tool was repaired on that set. With fresh servers 13.2% is left.
4. Go's own test cache. It costs nothing, and on the second set it could skip up to 25.0 to 32.0%.

So the tool has three numbers from three ways of looking: 1.87%, 18.1% and 21.4%. All are under 25%, but none of them is a clean test that was announced before. Go's cache is a different argument: something free may already skip as much or more. What a project would save that records every version is not known.

**No planted bug was wrongly skipped by the final version.** In Argo CD itself this rests on only 5 changes that count (60 were planned). That alone rules out only a share above 45%. The stronger fact is that 624 skipped tests were run for real and none broke.

The rule was written down before any result: 50% or more of the test time of Argo CD skipped, build the full tool. 25 to 50%, only a version for library updates. Under 25%, stop and publish. Before the second set was run, one condition was added: the middle case also needs 25% on the library updates alone. The second set decides. No number of it was seen before recorder, rule and settings were [frozen](docs/DESIGN.md#stop-rules-fixed-before-any-result).

| Argo CD, 100 real commits in each set | First set, the tool was repaired on it | Second set, untouched before |
|---|---|---|
| End-to-end tests, each recorded twice | 55 | 564 |
| **Test time that could be skipped** | 21.4% | **1.87%** (at most 17.2% possible) |
| **Left of it when Argo CD pays for fresh servers** | **13.2%** | **0.9%** |
| The same two without the later test files (worked out after the result) | does not occur | 18.1% and 7.6% |
| Go's own test cache, at best | 14.0 to 17.0% | 25.0 to 32.0% |
| Code commits: this tool, Go's cache at best | 22.2%, 19.7 to 22.5% | 2.7%, 35.8 to 46.3% |
| Library updates: this tool, Go's cache at best | 20.8%, 0 to 3.7% | 0.1%, 3.3% |
| Commits on which nothing is skipped | 59 | 75 |

- **Why fresh servers.** A test can leave something behind in a shared server. So single tests can be skipped only if each has servers of its own. Argo CD's CI shares them. Starting them takes 14.8 seconds and an average test 4.6 ([measured](results/argocd/baseline-arm/server-start.txt)). The third line takes the faster way for each commit. If Argo CD keeps sharing servers, the tool can skip only everything or nothing. That gives 0% in both sets, and the cause is in the recordings, not in the commits: some tests can never be skipped, because they talked to an outside server, the recorder gave a warning, they skip themselves, or they read a folder that is not in the source code. In the first set these are 5 of 55 tests, and on 16 of 100 commits every other test was skipped. In the second set these are 80 of 564 tests with 11.4% of the time, so even a commit that changes nothing would skip only 88.6%. On 2 of 100 commits every other test was skipped. A project whose tests start their own servers does not pay this.
- **Go's cache costs nothing and is there today.** It keeps the result of a whole test program if nothing it knows of has changed. The higher number leaves out that a server changed, which would be wrong here. Both leave out that tests read files. In the second set 25 commits change no Go program, so Go's cache would keep everything. On 18 of these a file changed that builds the test environment, such as the CI workflow or a Dockerfile, and then this tool runs everything.
- **The number stands on [declared exceptions](study/argocd/settings.json),** each with a reason. The largest: every program with Google's protobuf library reads its own file when it starts. If that counts, it is 4.6% in the first set and 1.8% in the second. With no exception it is 0%: Argo CD's servers talk to a Kubernetes API that was not recorded.

Raw: [first set](results/argocd/replay-4/summary.txt), [second set](results/argocd/second-set/summary.txt).

## Was a test wrongly skipped?

**None was, in any round with the frozen version.** In Argo CD itself 5 planted changes count (the goal was 60) and none was missed, which alone rules out only a share above 45% (one-sided, 95%). The stronger fact: in 32 changes all 624 skipped tests were run for real, and none broke. None of this means "no risk". The table gives the highest true share that still fits (one-sided, 95%).

| Bugs planted on purpose, then every skipped test run | Broke a test, and something was skipped | Missed | The true share can still be up to |
|---|---|---|---|
| Argo CD, its libraries and its data files, frozen version | **5** | 0 | **45%** |
| Toy project, random changes, frozen version | 150 | 0 | 2.0% |
| Toy project, traps made by hand | 36 | 0 | no share, they are not random |
| Helm, 300 random changes, an older version of the rule | 69 | 0 | 4.2% |

- **One trap was missed twice, by older versions:** a test left something in a shared server, and a later test broke. One more rule fixes it (tests that share a server run together), and the last round with new seeds shows that it works.
- **The plan asked for 60 bugs in Argo CD that count.** There are 5. Of 66 changes that were worked through, 34 made the rule run everything, and 27 broke none of the 55 tests. ([Details](results/argocd/planted/round1/README.md).) So in Argo CD itself "no wrong skip" is thin.
- In the toy 221 random changes broke a test. For 71 of them every test ran, so nothing could be missed. Over all 221 the limit is 1.3%. Of the traps 71 broke a test, and for 35 of these every test ran.
- The judge itself was tested: made to skip a test that a planted bug breaks, it [reported it](results/argocd/planted/sabotage/report.txt).

Raw: [Argo CD](results/argocd/planted/round1/report.txt), [the others](results/bench/README.md).

## The stop rules

| Rule | Result |
|---|---|
| 1. A free tool does this already | No, as far as I found ([list](docs/RIVALS.md)). Four were run on a toy. All skip the server's test if the server was built before the tests |
| 2. Two recordings refuse more than 5% of each other's skips | 2.5% in the second set, 2.5% in the first. With unclean recordings it was 26.8%, [see below](#where-it-went-wrong) |
| 3. More than 10% of the tests fail while recorded | None of 561 tests of Argo CD. etcd: 1 and 2 of 282 |
| 4. Time skipped | **1.87%, library updates alone 0.11%: under 25%, so stop and publish** |
| 5. A wrong skip that no simple rule fixes | Not reached. The one kind of wrong skip, in older versions, was fixed by one rule |

## Where it went wrong

- **The first try skipped 0%.** Every Go program looks at its own list of modules when it starts, and that counted as an input. The first set was then used to repair the tool. That is why it cannot decide.
- **Recordings that were not clean.** Some Argo CD tests leave a Helm lock file in the source folder, and every later test copied it. The two recordings then refused 26.8% of each other's skips. The folder is now put back before each test, and all 564 tests were recorded again, before the second set was touched.
- **A fault in the recorder:** a program could stay stopped for ever, without a warning, if its parent was killed while starting it. It was found in etcd. It is repaired, and the numbers for Argo CD are from after the repair. There it happened in none of 2,476 recordings ([list](results/argocd/recorded/README.md)). How often it happened in older recordings is not known.
- **Six of eight machines died in the round of bugs in Argo CD,** most likely because three questions about a change were asked at once and memory ran out. Asked one after the other, one question takes up to 9.8 GB of 16 ([log](results/argocd/planted/round1/memory.txt)), and no machine died. Ten changes whose verdict was lost were judged again, and each came out the same ([list](results/argocd/planted/round1/judged-twice.tsv)).
- **The estimate for older commits is too low.** One cause is the later test files above. They do not occur in the first set, and neither I nor the check before the replay looked for them. In the first set I had recorded older versions too, near the 51st and the 100th commit. They refuse none of 189 skips, and with them 9.9% instead of 9.3% and 36.9% instead of 26.4% could be skipped ([1](results/argocd/older/51/summary.txt), [2](results/argocd/older/101/summary.txt)). Each of these two checks is only 10 commits. A fair number for the second set needs recordings of many versions. That was not done, because the plan allows one try.
- **Three of the 24 jobs of the replay died,** and again with the same inputs. Every log that was kept ends at the same commit. Most likely memory ran out. They finished with one question at a time instead of three. On the first set that gives the same answers, byte for byte. Nobody had opened an answer before all 24 were there ([runs and checksums](results/argocd/second-set/README.md)).

## What I would do differently

- **Record again every few commits,** or treat test files in "fitted" like functions: leave out what the older version does not have. Either has to be decided before the measurement.
- **Before the one replay, work out the highest number it can show.** The list of changed test files was there. It would have shown the problem in minutes.
- **Count first how often a bug planted in Argo CD breaks a test.** Then it is clear beforehand that 60 that count take far more than one night.

## etcd, for practice

29.2% over 39 commits that change code or libraries. Go's own cache: 28.2 to 32.7%. Every library update runs everything. These recordings are from before the last repair, and no bug was planted ([study](study/etcd/README.md)).

## What others can use

- **The recorder** (`internal/trace`): which functions, files, variables and servers each test of an unchanged Go program touches, also in servers it only talks to. 131 mistakes were planted in it, and its tests notice 129 on ARM and 130 on x86 ([list](results/recorder/planted.txt)).
- **The comparison of two builds** (`internal/objects`): what differs between two versions of a program, by function and variable, also in libraries.
- **The traps and the planted changes** (`bench`): 79 traps and a generator for any Go project, to test a tool that skips tests.
- **The numbers for Go's own cache** on 200 commits of Argo CD and 60 of etcd.

## What was not tested

- x86. Argo CD's own CI runs there. All this is ARM. (The recorder's own tests pass on both.)
- Real bugs from a project's history, and changes in more than one place at once.
- Bugs in tests other than the 55 of the first set, and bugs of settings, tools or the cluster.
- Files that a test leaves outside of the source folder, such as clones in `/tmp`. They were not removed between recordings.
- C code, vendored modules and submodules. Clock, chance and the order of threads are not watched.
- No person has reviewed the code.

## How to repeat it

On Linux with Go 1.27.5: `make check` for the tests, `make bench` for the short round of planted changes, `make bench-full` for the long one. The steps for Argo CD are in [study/argocd](study/argocd/README.md). To add up the saved answers again:

```sh
python3 study/argocd/sum.py --whole study/argocd/commits-2.tsv results/argocd/times-all-2.tsv results/argocd/second-set/[1-8]-[1-3]
python3 study/argocd/net.py 14.8 results/argocd/times-all-2.tsv results/argocd/second-set/[1-8]-[1-3]
python3 study/argocd/later_files.py study/argocd/commits-2.tsv results/argocd/times-all-2.tsv 14.8 results/argocd/second-set/[1-8]-[1-3]
```
