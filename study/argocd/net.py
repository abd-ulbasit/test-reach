#!/usr/bin/env python3
"""What is left of the time skipped when every test that runs must get servers of its own.

  net.py START TIMES FOLDER...

START is the seconds that stopping and starting the servers takes, TIMES the seconds of each test,
FOLDERS the parts of a replay. The rule may skip single tests only if each test has its own servers.
A CI that shares servers pays START for every test that still runs. It can also choose, for each
commit, to run everything with shared servers as before, if that is faster. Then it never loses.
Building, and asking the rule, are not counted. Counting them would make it worse.
"""
import collections, csv, gzip, sys


def net(runs, seconds, start):
    """runs is {commit: tests that still run}. The result is in shares of running everything as before."""
    plain = sum(seconds.values())
    fresh = {c: sum(seconds[t] + start for t in tests) for c, tests in runs.items()}
    return {
        "skipped": 1 - sum(seconds[t] for tests in runs.values() for t in tests) / (plain * len(runs)),
        "always": sum(fresh.values()) / (plain * len(runs)),
        "choose": 1 - sum(min(f, plain) for f in fresh.values()) / (plain * len(runs)),
        "faster": sum(f < plain for f in fresh.values()),
        "need": 1 - plain / (plain + start * len(seconds)),
    }


def main(start, times, *folders):
    with open(times) as f:
        seconds = {line.split("\t")[0]: float(line.split("\t")[1]) for line in f}
    runs, seen = collections.defaultdict(set), set()
    for folder in folders:
        with gzip.open(f"{folder}/answers.tsv.gz", "rt") as f:
            for r in csv.DictReader(f, delimiter="\t", quoting=csv.QUOTE_NONE):
                key = r["sha"], r["test"]
                assert key not in seen, f"{key} is there twice"
                seen.add(key)
                runs[r["sha"]]
                if r["both"] != "skip":
                    runs[r["sha"]].add(r["test"])
    assert len(seen) == len(runs) * len(seconds), f"{len(seen)} answers for {len(runs)} commits and {len(seconds)} tests"
    n = net(runs, seconds, float(start))
    print(f"{len(runs)} commits, {len(seconds)} tests, {sum(seconds.values()) / len(seconds):.1f} seconds for a test, {start} to start the servers")
    print(f"  share of the test time skipped:                                   {n['skipped']:.1%}")
    print(f"  time with fresh servers for every test that runs, all as before = 100%: {n['always']:.0%}")
    print(f"  saved if the faster way is chosen for each commit:                {n['choose']:.1%} (faster on {n['faster']} commits)")
    print(f"  share of the tests that must be skipped before fresh servers pay: about {n['need']:.0%}")


if __name__ == "__main__":
    main(*sys.argv[1:])
