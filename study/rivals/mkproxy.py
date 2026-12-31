"""Writes a module proxy with two versions of example.com/lib. v1.1.0 changes only a function nothing calls."""
import os, sys, zipfile

d = sys.argv[1] + "/example.com/lib/@v"
os.makedirs(d, exist_ok=True)
mod = "module example.com/lib\n\ngo 1.24\n"
for version, unused in (("v1.0.0", "2"), ("v1.1.0", "3")):
    prefix = f"example.com/lib@{version}/"
    with zipfile.ZipFile(f"{d}/{version}.zip", "w") as z:
        z.writestr(prefix + "go.mod", mod)
        z.writestr(prefix + "lib.go", "package lib\n\nfunc Used() int { return 1 }\n\nfunc Unused() int { return %s }\n" % unused)
    open(f"{d}/{version}.mod", "w").write(mod)
    open(f"{d}/{version}.info", "w").write('{"Version":"%s","Time":"2026-01-01T00:00:00Z"}' % version)
open(d + "/list", "w").write("v1.0.0\nv1.1.0\n")
