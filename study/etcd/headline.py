"""Prints the share of test time that could be skipped, code and library commits first.

usage: headline.py REPLAY     (a folder that join.py filled, with bare/ for no exceptions)

Commits of the kind "other" touch neither code nor libraries, and any list of paths would skip
them, so they do not lead.
"""
import csv, sys

CHANGES = ("code", "library", "code+library")
COLUMNS = (("fitted", "skipped_s"), ("as it is", "asis_s"), ("at best", "best_s"), ("Go, test program", "gocache_s"), ("Go, all programs", "wholecache"))


def rows(path):
    with open(path) as f:
        return list(csv.DictReader(f, delimiter="\t", quoting=csv.QUOTE_NONE))


def share(of, column):
    saved = sum(float(r["seconds"]) * (r[column] == "skip") if column == "wholecache" else float(r[column]) for r in of)
    return saved / sum(float(r["seconds"]) for r in of)


for folder, label in ((sys.argv[1], "with the declared exceptions"), (sys.argv[1] + "/bare", "with no exception")):
    all_ = rows(f"{folder}/sums.tsv")
    print(f"{label}\n{'commits':28}" + "".join(f"{name:>18}" for name, _ in COLUMNS))
    for name, kinds in (("code and library", CHANGES), ("  code", ("code",)), ("  library changes", ("library", "code+library")), ("all", CHANGES + ("other",))):
        of = [r for r in all_ if r["kind"] in kinds]
        print(f"{name + ' (' + str(len(of)) + ')':28}" + "".join(f"{share(of, c):18.1%}" for _, c in COLUMNS))
    print()
