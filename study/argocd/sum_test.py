"""Checks that sum.py refuses a replay with a hole: python3 study/argocd/sum_test.py"""
import contextlib, io, os, runpy, sys, tempfile

os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".."))
COMMITS, TIMES = "study/argocd/commits.tsv", "results/argocd/times-slice.tsv"
PARTS = [f"results/argocd/replay-4/{n}" for n in range(1, 9)]


def add(*args):
    out = io.StringIO()
    sys.argv = ["sum.py", *args]
    with contextlib.redirect_stdout(out):
        runpy.run_path("study/argocd/sum.py")
    return out.getvalue()


out = add("--whole", COMMITS, TIMES, *PARTS)
assert "all commits, not rounded: 21.4084%" in out and "library commits, not rounded: 20.7813%" in out, out
assert "run on every commit: 5 of 55, 7.2%" in out and "every other test is skipped: 16\n" in out, out
assert all(line in out.splitlines() for line in add(*PARTS).splitlines()), "--whole changes a number"

with tempfile.TemporaryDirectory() as d:
    with open(TIMES) as f, open(f"{d}/short.tsv", "w") as g:
        g.writelines(f.readlines()[1:])
    for name, args, text in (
        ("a part of the commits is missing", [COMMITS, TIMES, *PARTS[:2], *PARTS[3:]], "no answer for 715 pairs"),
        ("a part is there twice", [COMMITS, TIMES, *PARTS, PARTS[0]], "are there twice"),
        ("tests are missing", [COMMITS, "results/argocd/times-all.tsv", *PARTS], "no answer for"),
        ("a test too many", [COMMITS, f"{d}/short.tsv", *PARTS], "not in the lists"),
        ("other commits", ["study/argocd/commits-2.tsv", TIMES, *PARTS], "no answer for"),
    ):
        try:
            add("--whole", *args)
        except AssertionError as e:
            assert text in str(e), f"{name}: {e}"
        else:
            raise SystemExit(f"went unnoticed: {name}")
print("ok")
