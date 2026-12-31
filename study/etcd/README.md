# The etcd study

The same questions as for Argo CD, asked of a second project where every test starts its own
servers. Practice: it decides none of the stop rules.

## The numbers

A first number: the recordings (run 53036475232) were made before the latest repairs of the
recorder, and before `record.sh` cleaned the clone between runs.

Share of the test time that could be skipped, over the 39 commits that change code or libraries
("fitted", with the declared exceptions; `headline.py` over `results/etcd/replay-1`):

| Commits | The rule | Go's cache, test program | Go's cache, all programs |
|---|---|---|---|
| code and library (39) | 29.2% | 32.7% | 28.2% |
| code (28) | 40.7% | 41.9% | 35.7% |
| with library changes (11) | 0.0% | 9.1% | 9.1% |
| all (60) | 52.5% | 56.2% | 53.3% |

- **On code commits the rule skips no more than Go's cache does at best.** Go's two columns are
  upper ends: they leave out that a test reads files, and the first one that a server changed.
- **All 11 commits with library changes run everything.**
- With no exception at all the rule skips 0.1% over the 39 and 0.3% over all 60.
- The other 21 of the 60 touch neither code nor libraries. Any list of paths would skip those, so
  the number over all 60 does not lead.
- The numbers take each test to start in a clean source folder. `record.sh` now sees to that. A CI
  that wants to skip single tests has to do it too, and etcd's own CI does not, as far as we know.
- "fitted" is not a limit: older code may have called a function that both versions have.

## Tests that fail while recorded

For stop rule 3 (tests that pass plain and fail recorded, of all that pass plain): 1 of 282
(0.4%) in recording 1, 2 of 282 (0.7%) in recording 2. See `results/etcd/recording/check.txt`.

- `TestEtcdHealthyWithTinySnapshotCatchupEntries`, both recordings: **too slow.** The test gives
  1000 puts, each by a new etcdctl process, 30 seconds. Plain, the whole test takes 7 to 9
  seconds. Recorded, it ends with "context deadline exceeded" and no other error.
- `TestCtlV3WatchInteractivePeerTLS`, recording 2 only: **a fault of the recorder, repaired on 1
  January.** The test makes etcdctl start one `echo` after the other and kills it while it does so.
  If etcdctl died in the moment between starting a program and reporting it to the recorder, the
  new program stayed stopped for ever. It held etcdctl's terminal and its connection. So the server
  waited its full 7 seconds for a client that was gone (0.007 plain), and the leak check found the
  test still reading that terminal. A small program that is killed the same way showed the fault in
  2 of 200 tries, and none after the repair. That this happened in the run above fits all that its
  log says, but the recording of a failed test is not kept, so it is not proven.
- The fault was silent. In a test that passes all the same, the program that never ran would be
  missing from the record without a warning. How often that happened in the recordings used here is
  not known. The next ones are made with the repaired recorder.

## A limit of the tool: Go workspaces

etcd is one workspace (`go.work`) of several modules. `reach snap` lists the root `go.sum` as
compiled, not the `go.sum` of the other modules, and it lists their `go.mod` only for modules that a
described program uses. A change in one of the others counts as a file that nobody read, and every
test runs. In commit `37e763164b` (the bbolt update) `etcdutl/go.sum` and `server/go.sum` are such
files; in `f85a0b355c` also `cache/go.mod`. This is not excused by any setting.

## The commits

`select.py` says how they were chosen: the newest 60 changes on main up to the recorded version,
along the first parent. etcd's Prow jobs run the end-to-end tests for every change, so none is
left out. `commits.tsv` was committed before any result existed.

## The settings

`settings.json` holds a reason for each entry but the build inputs, which are these:

- `.go-version` chooses the Go version that etcd is built with.
- `Makefile`, `scripts/build.sh`, `scripts/build_lib.sh`, `scripts/test.sh` and
  `scripts/test_lib.sh` are how etcd's CI builds the programs and starts the tests.

A build input makes every test run when it changes. `record.sh` does not use these files, so the
list can only make more tests run.

## Code that knows its own program file

`go list -deps` of the five programs at ebc79446e, searched for `os.Executable(`, `/proc/self/exe`
and `os.Args[0]`, standard library apart:

| Where | What for | In |
|---|---|---|
| protobuf internal/detrand | opens the file and hashes parts of it | all five |
| OpenTelemetry sdk/resource | the file's name, for the service name | server, test programs |
| gofail runtime | the path, to attach gdb in a "break" failpoint | test programs |
| cobra, pflag | the name, in usage text and to tell its own tests | all five |
| lumberjack | the name, for a log file | server, test programs |
| server/embed journal writer | the name, for the system log | server, test programs |

One line for each program therefore excuses "the program X, read as a file by itself". The lines were written
after Argo CD's result was seen. Every number is given with and without the exceptions.

## Tags

The servers and tools are built without tags and the test programs with `-tags=e2e`. `reach snap`
takes one set of tags, so `snapshots.sh` calls it twice and `merge` joins the two.

## Not the same as etcd's CI

- etcd's CI builds with failpoints (`make gofail-enable`) and fetches the last release for the
  upgrade tests. `record.sh` does neither, and tests that need either skip themselves.
- `record.sh` puts the clone back before every run. The recordings of run 53036475232 were made
  before it did: in them three tests find a data folder that the plain run left in the source tree,
  and run after every change.
