# Bugs planted in Argo CD, round 1

1 January 2027, ARM. The list of 300 changes was made and committed before any result
(`study/argocd/planted/round1`). Recorder, rule and settings are the frozen ones.

| | Changes |
|---|---|
| Worked through, in the order of the list | 66 of 300 |
| The rule ran every test, so nothing could be missed | 34 |
| The rule skipped something, and no test broke | 27 |
| **The rule skipped something, and a test broke: these count** | **5** |
| With a wrong skip | **0** |

- **The goal was 60 that count. 5 is far from it.** 0 of 5 leaves room for a true share of up to 45% (one-sided, 95%).
- All 624 skipped tests of the 32 changes in the last rows were run for real, and none of them broke. So no wrong skip
  was seen in 32 changes with skips, which gives up to 8.9% of such changes. That number was not planned. It is weaker than it
  looks, because most of these changes break nothing at all.
- **Why so few.** Half of the changes make the rule run everything. Most of the others break none of the 55 tests. And a change
  with many skipped tests takes up to 19 minutes, because each skipped test gets fresh servers.

## Runs

| Run | Parts | |
|---|---|---|
| 53082422228 | 1 to 4 | 1 and 4 died. 2 and 3 were stopped by me after they had saved 6 changes |
| 53083472339 | 5 to 8 | all four died |
| 53083785602 | 1 | stopped by me, saved nothing |
| 53087442572 | 5 to 8 | complete |
| 53087760149 | 1 to 4 | complete, without the 6 changes above |

The machines died most likely because three questions about a change were asked at once and memory ran out. There is no log of their memory. One question alone takes up to 9.8 GB (`memory.txt`),
and a machine has 16. Now they are asked one after the other. Ten changes had been judged by jobs that died or saved nothing. Their
logs still show the results, and the second time each came out the same (`judged-twice.tsv`).

In the report, "(0, 0)" after a change that runs everything means that the two extra questions, one for each recording alone, were
not asked.
