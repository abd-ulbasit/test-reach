#!/usr/bin/env python3
"""Adds up the parts of a replay: how much of the test time could have been skipped.

  sum.py [--whole COMMITS TIMES] FOLDER...

Each FOLDER holds sums.tsv, why.tsv.gz and answers.tsv.gz of one part. With --whole it stops unless
every commit of the list COMMITS is there with every test of TIMES, and it prints the two numbers
that stop rule 4 goes by without rounding. A result that decides something is added up this way.

A part is some of the commits, and maybe only some of the tests. Lines for the same commit are added
up. That gives the same as asking for all tests at once, because each part also knows which files
and programs the other tests used (replay/others.go).

The recordings are of the newest version, and most commits are older. In "as it is" all that was
recorded counts. "fitted" leaves out functions that the older version does not have. In both, a
function that only the older version has counts as entered by every test. In "at best" it counts as
entered by none. None of the three is a limit: older code may have called a function that both
versions have, and a recording of the newest version does not show that. So each can be too high.
How far off "fitted" is can only be measured with recordings of older versions.
"shared servers" is "fitted" for a CI in which all these tests share servers: if one runs, all
run. "protobuf counts" is "fitted" without the exception for programs that hash their own file when
they start: every test uses both programs, so nothing is skipped once one of them differs. Without
any exception at all it would be 0%, because every test talks to the Kubernetes API, which is not
recorded. The two columns for Go's own cache are upper ends: they leave out that a file
read by a test may have changed, and the first one would even be wrong when only a server changed.
"""
import collections, csv, gzip, sys


whole, folders = [], sys.argv[1:]
if folders[0] == "--whole":
    whole, folders = folders[1:3], folders[3:]


def rows(name, zipped):
    out = []
    for folder in folders:
        with (gzip.open(f"{folder}/{name}.tsv.gz", "rt") if zipped else open(f"{folder}/{name}.tsv")) as f:
            out += csv.DictReader(f, delimiter="\t", quoting=csv.QUOTE_NONE)
    return out


def gocache(r):
    """Seconds that Go's own cache would keep. A study with several test programs has them in a column."""
    return float(r["gocache_s"]) if "gocache_s" in r else float(r["seconds"]) * (r["gocache"] == "skip")


def together(lines, key, add):
    """Adds up the columns in add over all lines that have the same key columns."""
    out = {}
    for r in lines:
        k = tuple(r[c] for c in key)
        if k not in out:
            out[k] = dict(r)
            continue
        for c in add:
            out[k][c] = str(round(float(out[k][c]) + float(r[c]), 1)) if "." in r[c] else str(int(out[k][c]) + int(r[c]))
    return list(out.values())


sums, why, answers = rows("sums", False), rows("why", True), rows("answers", True)
pairs = [(r["sha"], r["test"]) for r in answers]
assert len(pairs) == len(set(pairs)), "a commit and test are there twice"
parts = collections.Counter(r["sha"] for r in sums)
assert len(set(parts.values())) == 1, f"some tests are missing for some commits: {parts}"
if whole:
    with open(whole[0]) as f:
        want = {r["sha"][:10]: r["kind"] for r in csv.DictReader(f, delimiter="\t", quoting=csv.QUOTE_NONE)}
    with open(whole[1]) as f:
        names = {line.split("\t")[0] for line in f}
    missing = {(c, t) for c in want for t in names} - set(pairs)
    assert not missing, f"no answer for {len(missing)} pairs of commit and test, for example {min(missing)}"
    assert len(pairs) == len(want) * len(names), "answers for a commit or a test that is not in the lists"
    assert {r["sha"]: r["kind"] for r in sums} == want, "the kinds of the commits are not those of the list"
ADD = ["tests", "skipped", "seconds", "skipped_s", "asis", "asis_s", "best", "best_s", "skipped_a", "refused_by_b", "skipped_b", "refused_by_a"]
sums = together(sums, ["sha", "kind", "gocache", "wholecache"], ADD + ["gocache_s"] * ("gocache_s" in sums[0]))
why = together(why, ["sha", "row", "what"], ["tests"])
assert len(sums) == len(parts), "the parts do not agree on what a commit is"
kinds = ["code", "library", *sorted({r["kind"] for r in sums} - {"code", "library"})]
print(f"commits: {len(sums)}, tests in each: {', '.join(sorted({r['tests'] for r in sums}))}\n")
print("share of the test time that could be skipped, all commits of a kind together")
print(f"{'kind':14}{'commits':>8}{'fitted':>9}{'as it is':>10}{'at best':>9}{'protobuf counts':>17}{'shared servers':>16}{'Go, test program':>18}{'Go, all programs':>18}{'nothing skipped':>17}{'all skipped':>13}")
for kind in kinds + ["all"]:
    of = [r for r in sums if kind in (r["kind"], "all")]
    if not of:
        continue
    total = sum(float(r["seconds"]) for r in of)

    def share(f):
        return f"{sum(f(r) for r in of) / total:.1%}"

    print(f"{kind:14}{len(of):8}{share(lambda r: float(r['skipped_s'])):>9}{share(lambda r: float(r['asis_s'])):>10}{share(lambda r: float(r['best_s'])):>9}{share(lambda r: float(r['skipped_s']) * (r['wholecache'] == 'skip')):>17}{share(lambda r: float(r['seconds']) * (r['skipped'] == r['tests'])):>16}"
          f"{share(gocache):>18}{share(lambda r: float(r['seconds']) * (r['wholecache'] == 'skip')):>18}"
          f"{sum(r['skipped'] == '0' for r in of):>17}{sum(r['skipped'] == r['tests'] for r in of):>13}")

if whole:
    lib = [r for r in sums if r["kind"] == "library"]
    for name, of in (("all commits", sums), ("library commits", lib)):
        print(f"\nstop rule 4, {name}, not rounded: {100 * sum(float(r['skipped_s']) for r in of) / sum(float(r['seconds']) for r in of):.4f}%", end="")
    with open(whole[1]) as f:
        seconds = {line.split("\t")[0]: float(line.split("\t")[1]) for line in f}
    ran = collections.defaultdict(set)
    for r in answers:
        if r["both"] != "skip":
            ran[r["sha"]].add(r["test"])
    always = set.intersection(*(ran[c] for c in want))
    print(f"\n\ntests that run on every commit: {len(always)} of {len(names)}, {sum(seconds[t] for t in always) / sum(seconds.values()):.1%} of the time")
    print(f"commits on which every other test is skipped: {sum(ran[c] == always for c in want)}")

some = [r for r in sums if 0 < int(r["skipped"]) < int(r["tests"])]
skips = sum(int(r["skipped_a"]) + int(r["skipped_b"]) for r in some)
refused = sum(int(r["refused_by_b"]) + int(r["refused_by_a"]) for r in some)
print(f"\nstop rule 2, on the {len(some)} commits where some tests run and some do not:")
print(f"  {skips} skips from one recording alone, {refused} of them refused by the other" + (f" ({refused / skips:.1%}, limit 5%)" if skips else ""))

print("\nreason that comes up for the most tests, by commit")
top = {}
for r in why:
    n = int(r["tests"])
    if n > top.get(r["sha"], (0,))[0]:
        top[r["sha"]] = (n, r["row"], r["what"])
kind_of = {r["sha"]: r["kind"] for r in sums}
for (kind, row), n in collections.Counter((kind_of[s], t[1]) for s, t in top.items()).most_common():
    print(f"  {n:4} commits  {kind:12} {row}")

print("\nleading reason of each test that runs (commit and test pairs)")
for row, n in collections.Counter(r["row"] for r in answers if r["both"] == "run").most_common():
    print(f"  {n:6}  {row}")
