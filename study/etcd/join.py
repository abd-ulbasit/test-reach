"""Joins the parts of an etcd replay into one folder that sum.py reads.

usage: join.py OUT PART...     each PART holds sums.tsv, answers.tsv.gz and why.tsv.gz
"""
import gzip, sys

out, parts = sys.argv[1], sys.argv[2:]
for name, zipped in (("sums.tsv", False), ("answers.tsv.gz", True), ("why.tsv.gz", True)):
    lines, head = [], None
    for part in parts:
        with (gzip.open if zipped else open)(f"{part}/{name}", "rt") as f:
            first, *rest = f.read().splitlines(keepends=True)
        assert head in (None, first), f"{part}/{name} has other columns"
        head = first
        lines += rest
    data = "".join([head, *lines]).encode()
    with open(f"{out}/{name}", "wb") as f:
        f.write(gzip.compress(data, mtime=0) if zipped else data)
