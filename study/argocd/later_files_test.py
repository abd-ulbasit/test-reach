"""Checks later_files.py on both sets, and that it refuses a hole: python3 study/argocd/later_files_test.py"""
import contextlib, io, os, sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
os.chdir(os.path.join(HERE, "..", ".."))
from later_files import main

FIRST = ["study/argocd/commits.tsv", "results/argocd/times-slice.tsv", "14.8", *[f"results/argocd/replay-4/{n}" for n in range(1, 9)]]
SECOND = ["study/argocd/commits-2.tsv", "results/argocd/times-all-2.tsv", "14.8"]
SECOND += [f"results/argocd/second-set/{n}-{t}" for n in range(1, 9) for t in (1, 2, 3)]


def out(args):
    text = io.StringIO()
    with contextlib.redirect_stdout(text):
        main(*args)
    return text.getvalue()


assert out(FIRST) == "commits older than a test file that more than half of the tests read: 0 of 100\n"
with open("results/argocd/second-set/later-files.txt") as f:
    assert out(SECOND) == f.read(), "the saved output is not what the script says"
try:
    out(SECOND[:-1])
except AssertionError as e:
    assert "not complete" in str(e), e
else:
    raise SystemExit("a missing part went unnoticed")
print("ok")
