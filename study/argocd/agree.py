#!/usr/bin/env python3
"""Says how much two recordings of the same tests differ, and in what.

  agree.py FOLDER [MODULE NAME]     FOLDER holds agree.tsv and alone.tsv.gz, as the replay writes them.
                                    MODULE is the start of the project's own packages; NAME is its
                                    name. Without them they are those of Argo CD.

A thing that one recording saw and the other did not is what a third recording may also miss, so
this is the check on "record twice and take both together".
"""
import collections, csv, gzip, re, statistics, sys

folder = sys.argv[1]
OWN, PROJECT = sys.argv[2:4] if len(sys.argv) > 2 else ("github.com/argoproj/argo-cd/", "Argo CD")
MADE = re.compile(r" /tmp/| /root/\.kube/cache/")  # made anew by every run, most under random names


def table(f):
    return list(csv.DictReader(f, delimiter="\t"))


def module(what):
    name = what.split(" ", 1)[1].split("[")[0]
    if name.startswith(OWN):
        return f"{PROJECT}'s own code"
    if re.match(r"(internal/)?runtime\b", name):
        return "Go runtime"
    if "." not in name.split("/")[0] or "/" not in name:
        return "Go standard library"
    return "Kubernetes libraries" if re.match(r"(sigs\.)?k8s\.io/", name) else "other libraries"


with open(folder + "/agree.tsv") as f:
    agree = table(f)
with gzip.open(folder + "/alone.tsv.gz", "rt") as f:
    alone = table(f)

print(f"tests: {len({r['test'] for r in agree})}")
print("\nper test, the share of all things seen by either recording that one of them missed:")
for kind in dict.fromkeys(r["kind"] for r in agree):
    rows = [(int(r["both"]), int(r["only_a"]), int(r["only_b"])) for r in agree if r["kind"] == kind]
    share = [(a + b) / (n + a + b) if n + a + b else 0 for n, a, b in rows]
    print(f"  {kind:9} middle {statistics.median(share):7.2%}  highest {max(share):7.2%}  tests with no difference {share.count(0)} of {len(rows)}")

print("\nfunctions seen by one recording only, by where they are from (test and function pairs):")
count = collections.Counter()
for r in alone:
    if r["kind"] == "function":
        count[module(r["what"])] += int(r["tests"])
for name, n in count.most_common():
    print(f"  {n:6}  {name}")

print("\nfiles seen by one recording only (test and file pairs):")
files = [(r["what"], int(r["tests"])) for r in alone if r["kind"] == "file"]
print(f"  {sum(n for w, n in files if MADE.search(w)):6}  below /tmp" + (" or in the cache of kubectl" if PROJECT == "Argo CD" else ""))
print(f"  {sum(n for w, n in files if not MADE.search(w)):6}  elsewhere")
