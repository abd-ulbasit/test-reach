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
| 230,000 functions | Works, tried on kube-controller-manager | Works | Attaching takes minutes, I did not try it |
| Files, child programs, environment | Same tool sees them | No | Yes |
| Needs | ptrace, Linux | Nothing | Root |
| If a process escapes the recorder | It hits a trap and dies, loudly | Silent gap | Silent gap |

**Chosen: breakpoints.** The last row decided it. To compare versions: compiled package files plus the linker's own list of kept names and start-up order, not source text (misses compiler effects) and not finished programs (names are gone). It grew out of an earlier prototype that compared two builds of one program.

## Parts

1. **`reach arm`** writes a copy of a program with a trap at every function entry, and an index of names and original bytes. Functions it cannot cover are listed, and a change in one of them runs everything.
2. **`reach record`** starts the servers and the tests under ptrace. `reach mark NAME` ends one test and begins the next: it stops the servers, saves the hits, puts the traps back, and scans every goroutine stack for functions that are still running (a loop entered an hour ago would otherwise look unused). It also logs files opened, looked at, or missing, folder listings, every link on the way to a file, programs started, environment variables asked for by name, whose line number was looked up, servers contacted, and any system call it does not understand.
3. **`reach snap`** describes one version: every symbol by name with its content, what data it points at, start-up order, `-X` values, module list, Go version, flags, and the source tree with folder lists, links and modes.
4. **`reach plan`** compares two snapshots and the recordings, and decides.
5. **`bench`** plants changes and counts wrong skips.

## The rule

For a test, *touched* means: hit during the test, still running when it began, or hit while any server it used was starting. With several recordings, all of them together.

| Difference between the versions | Tests that run |
|---|---|
| Function (code, frame data) | Those that touched it |
| Data, types, embedded files, by variable name | Those that touched a function that can reach it through data |
| Start-up order, or a package's start-up list | All that used that program |
| Line numbers | Those that looked up the position of that function |
| Module list or `-X` value | Those that can reach it |
| File: content, mode, existence, link target | Those that opened it, looked at it, or found it missing |
| Folder: names in it | Those that listed it |
| Environment variable | Those that asked for it. A program not written in Go "asks for" all of them |
| Go version, build flags, base image, `reach` itself or its settings | All |
| A changed file that nothing compiled and nothing recorded touched | None, but only if the set-up was recorded too. Otherwise all, unless it is on a written list of harmless paths |
| Anything else: unknown name, unreadable object, C code, bytes we cannot explain | All that used that program |

A test also runs if it is new, failed or was skipped last time, contacted a server that was neither recorded nor declared, or if its recording has a warning. Two unknowns are never equal.

**Exceptions** (for example "line numbers used only for log lines") live in one file, each with a reason. The default is none. Reports show numbers with and without them.

## How each part is tested, and how a test could pass while the thing is wrong

| Part | Test | It could pass while wrong because | Counter-check |
|---|---|---|---|
| Recorder | Small programs with a known list of functions, threads, forks, loops, on ARM and x86 | The list was made by the recorder itself | Compare with Go's coverage counters, a second, unrelated method |
| Marks | A server with a loop entered before the mark; work that ends after the test | Timing hides it | Many random orders, printed seed |
| Snapshot | Each of 30 one-line changes must show up under the right name | We only try changes we thought of | Unexplained bytes in a package file are an error |
| Rule | One toy per row of the table; change each line of the rule, a test must fail | Toys are tiny | Random changes in Helm and etcd |
| Bench | A rule broken on purpose must be caught | The seed was seen while writing the rule | The seed is computed from the rule's own source, so a new rule gets changes nobody has seen |
| Argo CD | Two recordings of each test | Both miss the same thing | Plant changes in the servers and run the skipped tests for real |

## Known gaps, stated in every report

Clock, random numbers, thread timing, and memory that an earlier test left in a shared server. For the last one `reach` also prints a stricter number: a test then counts everything its server ran since it started.

## Stop rules (fixed before any result)

1. A free tool already does this: stop, help it.
2. **Recordings disagree:** over the replayed commits, more than 5% of the skips from one recording would be refused by the other: stop the shared-server design. Try a fresh server per test once, then stop.
3. More than 10% of tests that pass normally fail while being recorded, after two attempts to fix it: stop.
4. Test time skipped on Argo CD: 50% or more, go on. 25 to 50%, library updates only. Under 25%, stop and publish.
5. A wrong skip that one more simple rule cannot fix: stop. If a rule fixes it, add it and measure again with new seeds.

Order of work: Argo CD under the recorder comes before anything pretty, because rules 2 to 4 are the likely ends.
