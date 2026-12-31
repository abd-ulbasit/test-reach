#!/usr/bin/env python3
"""Shows who uses what the exceptions in settings.json excuse, so that their reasons can be checked.

  who.py FOLDER...     each FOLDER holds the recordings of some tests, one folder for each

An exception names a file or an address, not the program that used it. So a new reader would be
excused in silence. This lists all of them, in every recording it is given.
"""
import collections, glob, json, os, sys

SRC = os.environ.get("SRC", "/opt/reach-study/argo-cd")
seen = {part: collections.Counter() for part in ("servers that were not recorded", "git's own folder", "the folder dist", "programs under test, read as a file")}
records = 0
for folder in sys.argv[1:]:
    for path in glob.glob(f"{folder}/*/[0-9]*.json"):
        record = json.load(open(path))
        records += 1
        programs = record.get("Programs") or {}
        mains = {p["Path"]: p["Main"] for p in programs.values()}
        for proc in record["Procs"]:
            exe = os.path.basename(proc["Exe"])
            for c in proc.get("Conns") or []:
                if not c.get("Recorded") and not c.get("Nobody"):
                    seen["servers that were not recorded"][c["Addr"], exe] += 1
            for f in proc.get("Files") or []:
                names = [p[len(SRC) + 1:] for p in (f["Path"], f["Real"]) if p.startswith(SRC + "/")]
                missing = " (not there)" if f.get("Missing") else ""
                for n in names[:1]:
                    if n == ".git" or n.startswith(".git/"):
                        command = " ".join((proc.get("Args") or [])[:3])[:40]
                        seen["git's own folder"][f"{f['Op']} {n}{missing}", command] += 1
                    if n == "dist":
                        seen["the folder dist"][f["Op"], exe] += 1
                main = mains.get(f["Real"])
                if main and f["Op"] not in ("exec", "stat", "write"):
                    itself = programs.get(proc.get("Program") or "", {}).get("Main") == main
                    seen["programs under test, read as a file"][main, "itself" if itself else exe] += 1

print(f"{records} records")
for part, users in seen.items():
    print(f"\n{part}")
    by = collections.defaultdict(list)
    for (what, who), n in users.items():
        by[what].append((-n, who))
    for what, list_ in sorted(by.items()):
        print(f"  {what:60} " + ", ".join(f"{who} {-n}" for n, who in sorted(list_)))
