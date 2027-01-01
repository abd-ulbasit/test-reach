# The rehearsal with the recordings that decide

All 564 tests of Argo CD `804a02b4`, recorded with a clean source tree (see `../recorded/README.md`), asked about the 12 oldest
commits of the **first** set (runs 53079874962 and 53080422430, snapshots of run 53033791932). It is not the result: the second set is.
It was done to see whether two recordings of all tests agree. They refuse 1.9% of each other's skips.
Before the tree was cleaned it was 26.8% (`../rehearsal-unclean`).

The answers for the 55 tests of the first set are also used in `../older/101`.

Run 53111702417 asked the same again with one question at a time (`at_once=1`) instead of three. All 9 files came out the same, byte
for byte. It took 21 to 35 minutes for each job instead of 12 to 20.
