"""Takes the time of each test without the recorder from the results.tsv of a recording run.

usage: times.py results.tsv... > times.tsv     (every part of every recording)

A results.tsv line holds: package, test, plain result, plain milliseconds, recorded result,
recorded milliseconds. A test counts if it passed plain at least once, with the mean of its
passing plain runs. A test that never did (it fails or skips on this machine) is not in the list,
so it counts neither as run nor as skipped. Those, and tests that did not always pass plain, are
named on standard error.
"""
import collections, sys

seen = collections.defaultdict(list)  # test -> (plain result, ms)
for path in sys.argv[1:]:
    for line in open(path):
        package, name, plain, ms, _, _ = line.rstrip("\n").split("\t")
        seen[f"{package}/{name}"].append((plain, int(ms)))
for test, runs in sorted(seen.items()):
    good = [ms for result, ms in runs if result == "pass"]
    if good:
        print(test, f"{sum(good) / len(good) / 1000:.1f}", sep="\t")
    if len(good) != len(runs):
        print(f"{test}: plain results {', '.join(r for r, _ in runs)}", file=sys.stderr)
