# The second set: the result that decides

100 commits of Argo CD that were not looked at before recorder, rule and settings were frozen. 564 tests. Replayed once, 1 January 2027.

- `summary.txt`: what `sum.py --whole` prints. **1.8663% of the test time could be skipped, 0.1054% on library updates.**
- `net.txt`: what is left when every test that runs needs fresh servers (0.9%).
- `later-files.txt`: why it is so low. It was written after the result and decides nothing.
- `1-1` to `8-3`: the raw answers, part of the commits and part of the tests.

## Runs

| Run | Parts | |
|---|---|---|
| 53097728198, first attempt | 1 to 8 | parts 1 to 7 complete. The three jobs of part 8 died. The two logs that exist end at commit `15455e8bbd` |
| 53097728198, second attempt | 8 | the same inputs. All three died again. The two logs that exist end at the same commit |
| 53116064215 | 8 | complete, with one question at a time instead of three. These answers are used |

On the first set the change to one question at a time gives the same nine files, byte for byte (run 53111702417, `../rehearsal`).
`unopened.sha256` has the checksums of the 21 parts that were complete. It was published at 08:18 UTC, before part 8 was complete and
before any answer was opened. In it a folder `1-1` is called `replayed-1-1`.

`alone.tsv.gz` (what only one of the two recordings saw) is in the checksums but not here. It is 2.4 MB and does not depend on the
commits, so unpacked the eight copies for each part of the tests are the same. No number uses it.
