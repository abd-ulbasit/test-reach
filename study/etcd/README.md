# The etcd study

The same questions as for Argo CD, asked of a second project where every test starts its own
servers. Practice: it decides none of the stop rules.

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
- `record.sh` runs each test plain and then recorded in one folder. What a plain run leaves in
  the source tree is found there by the recorded run.
