#!/usr/bin/env python3
"""Adds up the raw results of planted changes: python3 scripts/round.py CHANGES.jsonl.gz

"bench merge" does this too, but it refuses a round in which one change has no result. This says how
many have none and counts the rest.
"""
import collections, gzip, json, sys


def limit(missed, broke):
    """The highest rate at which so few misses would still come up in one of twenty rounds."""
    def chance(p):
        total, term = 0.0, (1 - p) ** broke
        for k in range(missed + 1):
            total += term
            term *= (broke - k) / (k + 1) * p / (1 - p)
        return total
    low, high = 0.0, 1 - 1e-12
    while high - low > 1e-7:
        middle = (low + high) / 2
        low, high = (middle, high) if chance(middle) > 0.05 else (low, middle)
    return high


count, notes = collections.defaultdict(collections.Counter), []
with gzip.open(sys.argv[1], "rt") as f:
    for line in f:
        r = json.loads(line)
        c = r["Change"]
        n = count[c["Project"], "trap" if c.get("Trap") else "random"]
        n[r["Status"]] += 1
        if r["Status"] != "ok":
            if r["Status"] == "error":
                notes.append(f"no result: {c['ID']}, {c['Desc']}")
            continue
        n["selected"] += len(r.get("Selected") or [])
        n["tests"] += r["Tests"]
        n["broke"] += bool(r.get("Failed"))
        n["missed"] += bool(r.get("Missed"))
        if r.get("Missed"):
            notes.append(f"wrong skip: {c['ID']}, {c['Desc']}: {', '.join(r['Missed'])}")
        for key, text in (("NoAnswer", "the tool gave no answer, so all tests ran"), ("Hidden", "hidden"), ("MissedUnconfirmed", "failed once only")):
            if r.get(key):
                notes.append(f"{text}: {c['ID']}")

print(f"{'kind':14}{'judged':>8}{'no result':>11}{'broke a test':>14}{'wrong skips':>13}{'selected':>10}")
random = collections.Counter()
for (project, kind), n in sorted(count.items()):
    print(f"{project + ' ' + kind:14}{n['ok']:8}{n['error']:11}{n['broke']:14}{n['missed']:13}{n['selected'] / max(1, n['tests']):10.1%}")
    if kind == "random":
        random += n
print(f"\nrandom changes: {random['missed']} of {random['broke']} missed, so the true rate can still be up to {limit(random['missed'], random['broke']):.1%} for this mix of changes")
print("\n".join(notes))
