#!/usr/bin/env python3
"""How much of a replay is lost only because the recordings are newer than the commits.

  later_files.py COMMITS TIMES START FOLDER...

The recordings are of the newest version. Nearly every test reads the whole folder test/e2e/testdata.
If a file was added there later, a test has read a file that an older version does not have. The rule
can not account for that, so the test runs. A project that records the older version itself would not
see this. The script counts such commits, says how high the replay could have come at all, and what it
would show if exactly these reasons were left out. The last number explains. It decides nothing: this
was written after the result was known. START is as in net.py.
"""
import collections, csv, gzip, sys

from net import net

LATER = " was read, but it is not part of the source tree and nothing recorded made it"


def table(path, packed=False):
    with (gzip.open(path, "rt") if packed else open(path)) as f:
        return list(csv.DictReader(f, delimiter="\t", quoting=csv.QUOTE_NONE))


def main(commits, times, start, *folders):
    order = {r["sha"][:10]: r["kind"] for r in table(commits)}
    with open(times) as f:
        seconds = {line.split("\t")[0]: float(line.split("\t")[1]) for line in f}
    later, answers = collections.defaultdict(collections.Counter), collections.defaultdict(dict)
    for folder in folders:
        for r in table(f"{folder}/why.tsv.gz", True):
            if r["what"].endswith(LATER):
                later[r["sha"]][r["what"].removesuffix(LATER)] += int(r["tests"])
        for r in table(f"{folder}/answers.tsv.gz", True):
            answers[r["sha"]][r["test"]] = r
    assert set(answers) == set(order) and all(set(a) == set(seconds) for a in answers.values()), "the replay is not complete"
    # Files that were always there for nearly all tests are the folder that every test reads.
    files = {c: {f for f, n in later[c].items() if n > len(seconds) / 2} for c in order}
    hit = [c for c in order if files[c]]
    print(f"commits older than a test file that more than half of the tests read: {len(hit)} of {len(order)}")
    if not hit:
        return
    counts = {later[c][f] for c in hit for f in files[c]}
    assert len(counts) == 1, f"not the same tests each time: {counts}"
    # A test that reads the folder has one reason for each of the files. The others have fewer somewhere.
    spared = {t for t in seconds if any(int(answers[c][t]["reasons"]) < len(files[c]) for c in hit)}
    assert len(spared) == len(seconds) - counts.pop(), f"{len(spared)} tests do not read the folder, and that does not fit"
    never = {t for t in seconds if all(answers[c][t]["both"] != "skip" for c in order)}
    print(f"tests that read the folder: {len(seconds) - len(spared)} of {len(seconds)}, so they always run there")

    def runs(c, t):
        r = answers[c][t]
        return r["both"] != "skip" and not (c in hit and t not in spared and int(r["reasons"]) == len(files[c]))

    total = sum(seconds.values())
    top = sum(seconds[t] for c in order for t in seconds if t not in never and (c not in hit or t in spared))
    print(f"highest share that this replay could have shown: {top / total / len(order):.1%}")
    every = sum(total if c not in hit else sum(seconds[t] for t in spared) for c in order)
    print(f"  and if also the {len(never)} tests that ran on every commit could be skipped: {every / total / len(order):.1%}")
    print("share if exactly these reasons are left out (an explanation, not the result):")
    for kind in ["code", "library", "code+library", "all"]:
        of = [c for c in order if kind in (order[c], "all")]
        left = {c: [t for t in seconds if runs(c, t)] for c in of}
        n = net(left, seconds, float(start))
        print(f"  {kind:13}{len(of):4} commits  {n['skipped']:.1%}, after server starts {n['choose']:.1%} (faster on {n['faster']})")


if __name__ == "__main__":
    main(*sys.argv[1:])
