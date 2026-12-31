"""Says what two recordings of etcd's tests hold: how many tests passed, which have warnings,
which servers that nobody recorded they asked, and which of them use the same folder.

usage: check.py DOWNLOAD     (the folder that "gh run download" of an etcd-record run filled:
                              DOWNLOAD/etcd-RUNNER-RUN-PART/etcd/{results.tsv,rec})
"""
import collections, glob, json, os, re, sys

TREE = "/opt/reach-study/etcd/"


def parts(run):
    return sorted(glob.glob(f"{sys.argv[1]}/etcd-*-{run}-[0-9]*/etcd"))


results = collections.defaultdict(dict)  # test -> run -> (plain, recorded)
warnings, servers = [], collections.defaultdict(set)
tree = collections.defaultdict(lambda: (set(), set()))  # path below the source -> writers, readers
alive = set()
for run in (1, 2):
    for part in parts(run):
        for line in open(f"{part}/results.tsv"):
            package, name, plain, _, recorded, _ = line.rstrip("\n").split("\t")
            results[f"{package}/{name}"][run] = (plain, recorded)
        for folder in sorted(glob.glob(f"{part}/rec/*")):
            test = os.path.basename(folder).replace(".", "/", 1)
            for file in sorted(glob.glob(f"{folder}/*")):
                record = json.load(open(file))
                warnings += [(run, test, w) for w in record.get("Warnings") or []]
                for p in record["Procs"]:
                    program = record["Programs"][p["Program"]]["Main"] if p.get("Program") else p["Exe"]
                    if not p.get("Ended"):
                        alive.add((test, program))
                    for c in p.get("Conns") or []:
                        if not c["Recorded"] and not c["Nobody"]:
                            servers[c["Addr"]].add(test)
                    for f in p.get("Files") or []:
                        path = f["Path"]
                        if not path.startswith(TREE) or path.startswith(TREE + "bin/"):
                            continue
                        under = path[len(TREE):]
                        if ".etcd" not in under and f["Op"] != "write":
                            continue
                        key = "/".join(under.split("/")[:3])
                        if f["Op"] == "write":
                            tree[key][0].add(test)
                        elif not f["Made"] and not f["Missing"]:
                            tree[key][1].add(test)

print(f"tests: {len(results)}, by package: {dict(sorted(collections.Counter(t.split('/')[0] for t in results).items()))}")
for run in (1, 2):
    of = collections.Counter(f"plain {r[run][0]}, recorded {r[run][1]}" for r in results.values() if run in r)
    print(f"\nrecording {run}: {sum(of.values())} tests")
    for k, n in sorted(of.items()):
        print(f"  {n:4}  {k}")


def both(want, column):
    return sum(len(r) == 2 and all(v[column] == want for v in r.values()) for r in results.values())


print(f"\npassed in both runs: plain {both('pass', 0)}, recorded {both('pass', 1)}; skipped by the test itself in both: {both('skip', 0)}")
print("\nstop rule 3: tests that pass plain and fail recorded, of all that pass plain")
for run in (1, 2):
    plain = [t for t, r in results.items() if run in r and r[run][0] == "pass"]
    failed = sorted(t for t in plain if results[t][run][1] != "pass")
    print(f"  recording {run}: {len(failed)} of {len(plain)} ({len(failed) / len(plain):.1%}): {', '.join(failed)}")
print("\ntests that did not pass or skip alike every time")
for t, r in sorted(results.items()):
    if {v for v in r.values()} not in ({("pass", "pass")}, {("skip", "skip")}):
        print(f"  {t}: " + "; ".join(f"recording {n} plain {a}, recorded {b}" for n, (a, b) in sorted(r.items())))

print(f"\nwarnings: {len(warnings)}, in {len({t for _, t, _ in warnings})} tests")
for run, test, w in sorted(warnings):
    print(f"  recording {run}  {test}: {w}")

print("\nservers that nobody recorded (address: tests)")
by_port = collections.defaultdict(set)
for address, tests in servers.items():
    by_port[address].update(tests)
for address, tests in sorted(by_port.items()):
    some = "" if len(tests) > 5 else ": " + ", ".join(sorted(tests))
    print(f"  {address}  {len(tests)}{some}")

print("\nfolders in the source tree that tests write, or read without having made them")
for key, (writers, readers) in sorted(tree.items()):
    print(f"  {key}\n    written by {', '.join(sorted(writers)) or 'nobody'}\n    read, not made, by {', '.join(sorted(readers)) or 'nobody'}")
print(f"\nprograms still running when a test ended, the test programs apart: {sorted(alive) or 'none'}")
