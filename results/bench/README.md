# Planted changes, every round that was run

| Folder | When (UTC) | Version of the rule | Random changes that broke a test | Missed | Traps that broke a test | Missed |
|---|---|---|---|---|---|---|
| `quick-round1` | 31 December 2026 | before three reviews | 32, toy | 0 | 71 | **1** |
| `full-round1` | 31 December 2026 | before the last repairs | 215 toy, 79 Helm | 0 | 71 | **1**, the same one |
| `full-round2` | 1 January 2027 | frozen (`3b742d6`) | 221, toy | 0 | 71 | 0 |

- The trap that was missed: one test leaves something in a shared server, and that breaks a later test. The rule now has a row for it ("tests that share a server run together"). Stop rule 5 asked for a new measurement with new seeds after that. `full-round2` is it.
- Helm was not run again with the frozen version. It takes nine tenths of the time of a round.
- `full-round1` is not in `bench/ledger.jsonl`: one of its changes had no result, because of a mistake in the tool that wrote it, and the merge refuses a round with a hole. Its raw results are here, added up by `scripts/round.py`.
- There are 79 traps, and 71 of them break a test. The other 8 are harmless changes. For 6 of those the rule runs 2 to 5 of the 82 or 83 tests, for 2 it runs all of them (a function that nothing calls, a file in a folder that nobody lists).
