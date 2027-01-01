# Design: run only the end-to-end tests a change can reach

31 December 2026. Phase one, a test with stop rules, not the full tool. `reach` is a working name.

## Goal

Record what each end-to-end test makes real server processes run and read. After a change, say for every test "run" or "skip", with a reason. Skip only when every difference between the two versions is accounted for. When in doubt, run.

**The promise:** "Everything we recorded for this test is unchanged, and every change in this commit was looked at." Never "no bug will be missed".

**Not in this phase:** a proved checker, a service, other languages, servers inside containers, tests that run in parallel against one server, C code (any change there runs everything).

## Three ways to record, and the choice

| | Breakpoints, removed at the first hit | Go coverage counters | eBPF probes |
|---|---|---|---|
| Rebuild with changed code | No. The same compiled code, with trap instructions written over each function's first bytes | Yes, slower and different code | No |
| Library and runtime code | All of it | Not the runtime, not assembly | All of it |
| Very large programs | Works, tried on kube-controller-manager | Works | Attaching takes minutes, I did not try it |
| Files, child programs, environment | Same tool sees them | No | Yes |
| Needs | ptrace, Linux | Nothing | Root |
| If a process escapes the recorder | It hits a trap and dies, loudly | Silent gap | Silent gap |

**Chosen: breakpoints.** The last row decided it. To compare versions: compiled package files plus the linker's own list of kept names and start-up order, not source text (misses compiler effects) and not finished programs (names are gone). It grew out of an earlier prototype that compared two builds of one program.

## Parts

1. **`reach arm`** writes a copy of a program with a trap at every function entry, and an index of names and original bytes. Functions it cannot cover are listed, and a change in one of them runs everything.
2. **`reach record`** starts the servers and the tests under ptrace. **Every test gets freshly started servers while it is recorded.** Otherwise a value that one test makes the server load, and the next test only reads from memory, is missing from the second record. `reach mark NAME` ends one record and begins the next. For servers that cannot be restarted it puts the traps back, scans every goroutine stack for functions still running, and counts open files as used. It also logs files opened, looked at, or missing, folder listings, every link on the way to a file, programs started, environment variables and types asked for by name, whose line number was looked up, servers contacted, and any system call it does not understand. A file that the run made itself is listed without a hash: what is in it follows from what its writer used, and that is in the record.
   What the recorder must never do is miss an input without saying so. Four rules follow from that:
   - Every system call is in one of three lists: followed, known to tell the program nothing, or strange. A call that is in none of them gives a warning, as a strange one does, and a test with a warning is never skipped.
   - What a process already has counts again after each mark, because using it needs no new call: open files with the links that led to them, mapped files, watched folders, connections, and what the processes it came from had read.
   - A server is known by its socket, not by its address or by the process that opened it. If nobody listens at an address of this machine, the recorder tries it once itself: only a refusal counts as "nobody there".
   - A new process waits until its parent has reported it. A parent that is killed in that moment never does (found on 1 January in etcd's tests: the child stayed stopped for ever, and no record said so). Then the recorder takes the process in by itself and gives a warning, because what the parent had done to it is unknown. A process that nobody has reported when a record is written gives a warning too.
3. **`reach snap`** describes one version: every symbol by name with its content, what data it points at, start-up order, `-X` values, module list, Go version, flags, and the source tree with folder lists, links and modes.
4. **`reach plan`** compares two snapshots and the recordings, and decides.
5. **`bench`** plants changes and counts wrong skips.

## The rule

For a test, *touched* means: hit during the test, still running when it began, or hit while any server it used was starting. If that server came from another process (a start script, or a program that went to the background), what that one did before counts too. With two or more recordings, made in different orders, all of them together. A function that cannot get a trap counts as touched by every user of its program.

| Difference between the versions | Tests that run |
|---|---|
| Function (code, frame data, names of inlined functions) | Those that touched it |
| Data, types, embedded files, by variable name | Those that touched a function that can reach it through data |
| A type that changed, came or went | Also those that asked for a type by that name while running (`reflect.StructOf` and friends), and those that went through the list of all types |
| The list of tests in a test program | None because of the list: every test runs alone, chosen by name. The list of examples is data, as it says what they should print |
| A program under test, read as a file | Those in which that happened. The reason says whether the program read itself or another one did, so that an exception for the one does not cover the other |
| Start-up order, or a package's start-up list | All that used that program |
| Line numbers | Those that looked up the position of that function |
| Module list or `-X` value | Those that can reach it. The runtime itself looks in every program whether the list is one byte long, which it never is, to keep the linker from dropping it: that look does not count. Builds for tests need fixed commit and date stamps, or everything runs |
| File: content, size, executable bit, existence, link target | Those that opened it, looked at it, or found it missing. Whoever opened it may have asked for its executable bit too. A file that gets a second name (a hard link, or a rename) counts as opened there and then, because the new name does not say where it came from. Only a test that could see what changed counts as a reader for the row on files nobody read |
| A link outside the source tree on the way from a path in it | Those that followed it, unless everything outside is fixed by the image: where it leads now cannot be asked again |
| Folder: names in it, and whether each is a file, a folder or a link | Those that listed it |
| Environment variable | Those that asked for it, whatever value they saw, if it is not now what the recording began with. A program we do not look inside "asks for" all of them, so tests need a fixed list of variables. A variable that the snapshot says nothing about counts as changed |
| Go version, build flags, base image, the set of programs, `reach` itself or its settings | All |
| A changed file that nothing compiled and nothing recorded touched | All, unless it is on a written list of harmless paths, each with a reason. "Nobody we watched read it" is not enough: a container or the CI system may have |
| Anything else: unknown name, unreadable object, C code, bytes we cannot explain | All that used that program |
| The program differs, build ids apart, and the comparison found nothing | All that used that program. This is a thin net under the comparison: an edit that moves a line gives a difference, and then this row says nothing |

A test also runs if it is new, failed or was skipped last time, contacted a server that was neither recorded nor declared (with its version and the files it reads), started a program that was built during the run, if the recorder was told to leave out a folder that the settings do not speak for, or if its recording has a warning. Two unknowns are never equal.

A recording belongs to a version when the SHA-256 of the recorded program is that of the program which the old snapshot describes. The snapshot makes that program with the real `go build` or `go test -c`; a recording of any other build counts as a recording of something else. Files are held against the old snapshot too: a file with other content than it has there was recorded in another state. What a listing, a look at a file or a link gave is not in the record, so the recorder also notes the commit and the folder of the source (`reach record -C`), and both must be those of the old snapshot. A tree with changes that nobody committed equals no version.

**Exceptions** (for example "line numbers used only for log lines") live in one file, each with a reason. The default is none. Reports show numbers with and without them.

## Tests that share a server

The short round of 31 December had one wrong skip. A change made one test leave something behind in a shared server, and a later test failed because of it. The rule ran the first test and skipped the second. Stop rule 5 asks: can one more simple rule fix this?

"Run the later tests too" is not enough. It also goes wrong the other way: a test that is skipped leaves nothing behind, so a chosen test can pass although it fails in the full run.

**The rule: tests that share a running server, or anything else that lasts, are one unit. If one of them runs, all of them run, in the same order.** Then the chosen tests see exactly what they see in the full run. Everything is one unit unless the settings say `Isolated`, with a reason: each test starts its own servers and cleans up what it leaves elsewhere, in real use as well as while recording.

So the answer to stop rule 5 is yes, one simple rule fixes it. It costs a lot, and that has to be said with every number:

- **A CI that shares servers between tests**, as Argo CD's does within each parallel job, can only skip a whole job. That works for a commit that reaches none of its tests, and for nothing else.
- To skip single tests, such a CI must start fresh servers for each test. That costs time on every test that runs, and the time saved has to be counted after it.
- etcd's and Helm's tests start what they need themselves. For them nothing changes.

What is left over in a Kubernetes cluster, in Redis or in a file counts the same way: `Isolated` speaks for that too. If the reason given is wrong, a wrong skip is possible, and the tool can not see it.

## How each part is tested, and how a test could pass while the thing is wrong

| Part | Test | It could pass while wrong because | Counter-check |
|---|---|---|---|
| Recorder | Small programs with a known list of functions, threads, forks, loops, on ARM and x86 | The list was made by the recorder itself | Compare with Go's coverage counters, a second, unrelated method |
| Marks | A server with a loop entered before the mark; work that ends after the test | Timing hides it | Many random orders, printed seed |
| Snapshot | Each of 30 one-line changes must show up under the right name | We only try changes we thought of | Unexplained bytes in a package file are an error |
| Rule | One toy per row of the table; change each line of the rule, a test must fail | Toys are tiny | Random changes in Helm and etcd |
| Bench | A rule broken on purpose must be caught | The seed was seen while writing the rule, or the rule was edited until a seed came out clean | The seed is computed from all sources, generator included. Every run ever made goes into one list, and misses are added up over the list |
| Bench | Skipped tests are run and compared | A skip can hide a failure in a later test on the same server | The reduced run is compared with the full run |
| Argo CD | Two recordings of each test, the second in shuffled order | Both miss the same thing | Plant changes in the servers and run the skipped tests for real |

## Known gaps, stated in every report

Clock, random numbers, thread timing, and what an earlier test left behind in a shared server, in Redis, in the cluster or in a file, if the settings say that the tests are isolated and they are not. A changed file mode beyond the executable bit is not seen, as git does not keep it.  If servers were not restarted, `reach plan -carry` counts everything a server ran since it started, which saves much less. It is off unless asked for.

What the recorder does not see. An independent review (31 December) found 29 ways to use an input that left no entry and no warning. 25 are repaired. These are left, and each has a test that shows it (`knownGaps` in `internal/trace/silent_test.go`) or is written down here only:

- **Anybody who is not recorded and takes part:** a client that asks a recorded server for something, a program that changes a file which the run made, one that hands over an open file. So everything that takes part in a test must run under the recorder. A server that is contacted, a pipe as the command's standard input and a folder that is watched do give an entry or a warning. The command gets standard input, output and error, and no other open file of whoever calls `reach record`: GitHub's runner leaves a pipe of its own open in every step, and with it no test could ever be skipped. A command that needs another open file fails while it is recorded, and that is seen.
- The size and the date of a program under test, for somebody who only looks at its file and does not open it. Every shell and every Go program does that before it starts another one, so counting it would run every test after every change. A test that checks how big a program is can be skipped wrongly.
- Assembly that is entered past its first instruction is not listed as entered. A change in it counts as changed data, for everyone who can reach it.
- `/proc`, `/sys` and `/dev` are not recorded, apart from `/dev/shm`, the environment in `/proc`, and files reached through them.
- A program built with a profile (`-pgo`, or a `default.pgo`): `reach arm` refuses it. The recorder reads the arguments of a few functions, such as `syscall.Getenv`, and with a profile the compiler can copy those into their callers. Build with `-pgo=off` for the tests.
- A Go program that contains Google's protobuf library reads its own program file at every start. The library hashes it, and the hash decides about a random space in text output and about the order of two fields, on purpose, so that nobody relies on them. So every new build can differ there, and by the rule every test must run after every change of the program. A project can declare this as an exception. The gap is then: a test that does rely on such a text fails or passes at random after any change, and the tool does not foresee it. This holds for etcd, Helm and everything around Kubernetes.
- In a Go workspace (`go.work`) only the root `go.sum` counts as compiled, and a module's `go.mod` only if a described program uses the module. A change in another `go.sum` or `go.mod` counts as a file that nobody read, so every test runs (etcd, commit `37e763164b`). The safe direction.
- C code in a Go program: it is asked for nothing, so such a program counts as having read every variable. The studies build without C.
- A file that is changed and read within one tick of the file system's clock, threads that have a list of open files of their own, a trap inside a signal handler, and UDP, which always counts as a server nobody recorded. The C library opens UDP sockets towards addresses only to sort them, and the recorder can not tell that from real use, because what is written to an open socket is not followed. A project declares such an address with its reason.

## Stop rules (fixed before any result)

1. A free tool already does this: stop, help it.
2. **Recordings disagree:** over the replayed commits, more than 5% of the skips from one recording would be refused by the other, counting only commits where some tests run and some do not: stop.
3. More than 10% of tests that pass normally fail while being recorded, after two attempts to fix it: stop.
4. Test time skipped on Argo CD: 50% or more, go on. 25 to 50%, library updates only. Under 25%, stop and publish.
5. A wrong skip that one more simple rule cannot fix: stop. If a rule fixes it, add it and measure again with new seeds.

**How rule 4 is decided (written 1 January 2027, after a first result of 0% on the first set, before any result on the second).** The tool was repaired while looking at the first 100 commits, so they can not judge it. The second set (`study/argocd/commits-2.tsv`) is the next 100 older commits, picked by the same script.

- It is replayed once, when the rule, the recorder and the settings are finished. After that nothing is repaired for that number. If something breaks in the run itself, such as a machine that dies, only that part is started again, and the report says so.
- Its recordings are of its own newest commit, two of each test, with at least the 55 tests of the first set that exist there. In the end it is 564 tests: those of the 597 in the newest version that exist there too. When recorded, 561 pass and 3 skip themselves, so these 3 always count as run. (8 of the 561 had failed in the run without the recorder that gave the times. They have 0.6% of the time, and it is left as it is.)
- Before each test the source tree is put back to its commit. (Added 1 January, before the replay of the second set. A rehearsal with all tests on the first set showed that some tests leave a Helm lock file in the tree, and that every later test then copies it. The settings say that each test starts fresh, so the recordings have to do so. The recordings of all tests were made again.)
- The number that decides is the share of the test time skipped over all 100 commits together, in the column "fitted", with the declared exceptions, and with every test on fresh servers. Next to it the report gives: "as it is" and "at best", the number without exceptions, code and library commits apart, Go's own cache, and the number for a CI that shares servers.
- **What exactly is compared** (added 1 January, before the replay, after an independent check of this plan). The time of each test is the one in `results/argocd/times-all-2.tsv`. The number is not rounded before it is compared with 25 and 50. `sum.py --whole` prints it, and it stops if one of the 100 commits or 564 tests is missing.
- **What the middle branch needs** (added 1 January, before the replay, with the first set known: 21.4%, library updates alone 20.8%). "25 to 50%, library updates only" holds only if the share over the library commits alone is at least 25% too. Otherwise it is "stop and publish", because a version for library updates would then not pay either. This makes the rule stricter, not weaker.
- The number of the first set is reported too, as the one the tool was repaired on.
- **What is left after the start of the servers.** (Added 1 January, before the replay of the second set. It decides nothing, as rule 4 was written for the test time alone.) Single tests can only be skipped if each one has its own servers. Argo CD's CI shares them, so it would pay a start of 14.8 seconds ([measured](../results/argocd/baseline-arm/server-start.txt)) for every test that still runs, and an average test takes 4.6. The report says what is saved if, for each commit, the faster of the two ways is taken (`study/argocd/net.py`): on the first set 13.2% instead of 21.4%. A project whose tests start their own servers anyway does not pay this.
- "Fitted" is an estimate, and it can be too high: older code may have called a function that both versions have, and a recording of the newest version does not show that. A second review found this (1 January). So it gets checked, on the first set: the tests are also recorded at two older versions, the parents of the 50th and of the 100th commit, chosen by their place in the list. For the ten commits next to each (places 46 to 55 and 91 to 100 in the list), the answers from those recordings are held against "fitted" (`study/argocd/older.py`). The report gives the difference in the share of the time, and how many skips of "fitted" the nearer recording refuses.

**What is frozen, and since when.** The table is filled in before the second set is replayed.

| Part | Frozen at | When |
|---|---|---|
| The recorder (`internal/trace`, `internal/record`, `cmd/reach`, without their tests) | `303e815` | 1 January 2027, before the recordings that decide |
| The rule and the description of programs (`internal/rule`, `internal/objects`, `internal/snap`, without their tests) | `3b742d6` | 1 January 2027, after the first set was replayed with the frozen recorder ([21.4%](../results/argocd/replay-4/summary.txt)) |
| The settings with the declared exceptions (`study/argocd/settings.json`) | `4154ce7` | the same |
| The program that asks the rule about every commit (`study/argocd/replay`, without its tests) | `a12bd3c` | the same |
| How the answers are added up (`study/argocd/sum.py`, `study/argocd/net.py`) | `b2b6100`, `eeb4703` | 1 January 2027. Only the check for holes, the numbers without rounding and two lines about tests that always run came after the first set. Its numbers are the same as before |
| The second set and the times (`study/argocd/commits-2.tsv`, `results/argocd/times-all-2.tsv`) | `6972b83`, `691a3af` | 1 January 2027, before any result on the second set |
| The recordings of the second set | runs 53071065094, 53071127249, 53071202219, 53072682161 | 1 January 2027 |
| The snapshots of the second set | runs 53069941124 (part 1), 53078463496 (2), 53078522891 (3), 53087206841 (4 to 8) | 1 January 2027 |

**Bugs planted in Argo CD: what counts, and what follows** (written down here on 1 January while the round ran. Known then: six changes from two jobs that were cut off, one of them counts, no wrong skip. The counting is in the code since before the list of changes was made). A change counts if it broke a test and the rule skipped at least one test. Only then a wrong skip was possible. Every skipped test is run for real. The goal was 60 such changes. Each of the eight jobs works through a list that was fixed beforehand and starts no new change after 75 minutes, whatever it has found. The second set is replayed with the number reached, even if it is small, unless there is a wrong skip. The report gives the number and how large the true share of wrong skips can still be.

The planted changes of 1 January run on exactly this. If one of them shows a wrong skip, the rule changes before the second set is replayed, and this table with it. After the replay nothing changes for that number.

**Part 8 of the second set died and is repeated** (written 1 January, 08:18 UTC, with what came after it added at 08:56 UTC. No answer of the second set had been opened).

- **What happened.** The replay is run 53097728198 with 24 jobs: 8 parts of the commits, each with 3 parts of the tests. 21 jobs finished. All 3 jobs of part 8 died. Two logs end after the same commit, the seventh of that part, while the eighth was being worked on for 3 and for 5 minutes. The seven before took about 1 to 1.5 minutes each. The third log is lost ("lost communication with the server").
- **The likely cause is memory. It is not proved.** The eighth commit, `15455e8bbd`, changes code and a library. The replay keeps no log of its memory. (All 21 finished jobs had a peak of 13.6 to 13.9 GB, and a machine has 16. That says little: Go is told to stay below 13 GiB, and it uses what it may use.) In the repeat with the same inputs, two of the three jobs died again on the same commit (08:30 and 08:38 UTC). So it is that commit, and not chance.
- **The repeat.** The three jobs run again with the same inputs and code (attempt 2 of the same run). Next to them they may run with `at_once=1` instead of 3: the five questions about a commit are then asked one after the other. Nothing else changes: same commits, recordings, snapshots, times, rule and settings. No commit is left out.
- **First it must be shown that this changes no answer.** The rehearsal on 12 commits of the first set, all 564 tests, runs again with `at_once=1` (run 53111702417). Its answers must be the same as the saved ones (`results/argocd/rehearsal`), byte for byte. If not, it is not used. **Result, 08:54 UTC: all 9 files are the same** (answers, sums and reasons of the three test parts, 12 commits with 564 tests each). So part 8 starts now with `at_once=1`.
- **Which answers count.** For each of the three test parts, those of the job that finishes first, whichever way it ran. If both finish, they are compared byte for byte. If they differ, nothing is added up before the reason is known.
- **If that dies too,** part 8 is cut into smaller pieces, with the same kind of comparison first.
- **Nothing was exchanged.** The checksums of all files of the 21 finished jobs are in `results/argocd/second-set/unopened.sha256`, written before any of them was opened.

**Outcome** (1 January, 09:42 UTC). Part 8 finished with one question at a time. 1.8663% in all and 0.1054% on library updates, so rule 4 says stop and publish. Found only afterwards: on 81 of the 100 commits nearly every test had read a test file that the older version does not have yet, so this way of measuring could not have shown more than 17.2% (19.5% even for a tool that skips every test it could). The result stands as it is. [REPORT.md](../REPORT.md) explains it.

The recorder changes after this only for a fault that can cause a wrong skip. Then the tests are recorded again, and the report says so. A known fault that stays: on a machine without the system call `kcmp`, a process that is started in one rare way (`vfork` without shared memory) can keep the recorder waiting for ever. That is a run that does not end, not a wrong skip. The machines of the study have the call.

The attack on this design (31 December) changed it in nine places, and its author expects 25 to 40% on Argo CD, with about a one in ten chance of 50%. That was written down before any measurement.

Order of work: Argo CD under the recorder comes before anything pretty, because rules 2 to 4 are the likely ends.
