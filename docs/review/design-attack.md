# What the attack on the design found (31 December 2026)

A second agent tried to break the design before code was written. Each finding, and what was done.

| # | Finding | Tested by the attacker? | What changed |
|---|---|---|---|
| 1 | Lazy set-up in a shared server: test A triggers a `sync.OnceValue` loader, test B reads the cached value. B's record lacks the loader. Type caches in `encoding/json` do the same | Yes | Fresh servers for every recorded test. Otherwise everything the server ran since it started counts |
| 2 | Two recordings in the same order both miss it, so they agree | Yes | The second recording is shuffled. Commits where all or no tests run do not count in the 5% |
| 3 | "Nothing recorded read this file" is no proof: nginx in a container reads its settings from the repository, GitHub reads the workflow | Read in the source | Such a file makes everything run, unless a written list calls it harmless. Outside servers must name their files |
| 4 | Files read through descriptors opened by an earlier test leave no event | Yes | Open descriptors count at every mark. Folder handles are resolved |
| 5 | Names of inlined functions were filed under "line numbers", but `runtime.Caller` returns them | Yes | They count as frame data |
| 6 | A program rebuilt during the run escapes the traps quietly | Read in the source | Starting a program built during the run is a warning |
| 7 | `reflect.StructOf` finds types by name, with no pointer from the code | Yes | The names asked for are recorded and compared with types that came or went |
| 8 | "Everything since the server started" is not an upper limit: Redis, the cluster and /tmp live longer | Reasoned | Said in the known gaps |
| 9 | Editing the rule draws a new seed, so one can edit until it comes out clean. And a skip can hide a failure in a later test | Reasoned | One list of all runs, misses added up. Reduced run compared with full run |

It also expects the rule to skip nothing on Argo CD unless the commit and date stamps and the environment are fixed.
