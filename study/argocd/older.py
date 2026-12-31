#!/usr/bin/env python3
"""Checks the column "fitted" with recordings of an older version.

  older.py COMMITS TIMES FROM-TO FITTED... -- NEARER...

"fitted" is an estimate: the recordings are of the newest version, and an older version may have
called functions that they do not show. Here the same commits are asked again with recordings of a
version next to them. COMMITS is commits.tsv, TIMES the seconds of each test. FROM and TO are places
in the list, the newest commit is 1. FITTED are the folders of the replay with recordings of the
newest version, NEARER those of the replay with recordings of the version next to these commits.

A skip that "fitted" gives and the nearer recording refuses is what makes "fitted" too high.
"""
import csv, gzip, sys


def answers(folders, shas):
    out = {}
    for folder in folders:
        with gzip.open(f"{folder}/answers.tsv.gz", "rt") as f:
            for r in csv.DictReader(f, delimiter="\t", quoting=csv.QUOTE_NONE):
                if r["sha"] in shas:
                    key = r["sha"], r["test"]
                    assert key not in out, f"{key} is there twice"
                    out[key] = r["both"] == "skip"
    return out


def compare(fitted, nearer, seconds):
    """Both are {(commit, test): skipped}. Only what both know is compared."""
    both = sorted(fitted.keys() & nearer.keys())
    total = sum(seconds[t] for _, t in both)
    return {
        "pairs": len(both),
        "fitted": sum(seconds[t] for c, t in both if fitted[c, t]) / total,
        "nearer": sum(seconds[t] for c, t in both if nearer[c, t]) / total,
        "skips": sum(fitted[k] for k in both),
        "refused": sum(fitted[k] and not nearer[k] for k in both),
        "added": sum(nearer[k] and not fitted[k] for k in both),
        "alone": len(fitted.keys() ^ nearer.keys()),
    }


def main(args):
    cut = args.index("--")
    commits, times, places = args[:3]
    first, last = map(int, places.split("-"))
    with open(commits) as f:
        shas = [line.split("\t")[0][:10] for line in f][1:][first - 1:last]
    with open(times) as f:
        seconds = {t: float(s) for t, s in (line.rstrip("\n").split("\t") for line in f)}
    fitted, nearer = answers(args[3:cut], shas), answers(args[cut + 1:], shas)
    for name, have in (("fitted", fitted), ("nearer", nearer)):
        gone = set(shas) - {c for c, _ in have}
        assert not gone, f"{name} has no answers for {sorted(gone)}"
    r = compare(fitted, nearer, seconds)
    print(f"commits {first} to {last}, {r['pairs']} pairs of commit and test ({r['alone']} more are in one replay only)")
    print(f"  share of the time skipped: fitted {r['fitted']:.1%}, nearer recording {r['nearer']:.1%}, difference {r['fitted'] - r['nearer']:+.1%}")
    print(f"  skips of fitted: {r['skips']}, refused by the nearer recording: {r['refused']}" + (f" ({r['refused'] / r['skips']:.1%})" if r["skips"] else ""))
    print(f"  skips that only the nearer recording gives: {r['added']}")


if __name__ == "__main__":
    main(sys.argv[1:])
