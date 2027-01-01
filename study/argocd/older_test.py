"""Checks older.py on answers made by hand: python3 study/argocd/older_test.py"""
import contextlib, gzip, io, os, tempfile

import older

seconds = {"A": 10.0, "B": 30.0, "C": 60.0}
fitted = {("1", "A"): True, ("1", "B"): True, ("1", "C"): False, ("2", "A"): True}
nearer = {("1", "A"): True, ("1", "B"): False, ("1", "C"): True, ("3", "A"): True}
got = older.compare(fitted, nearer, seconds)
want = {"pairs": 3, "fitted": 0.4, "nearer": 0.7, "skips": 2, "refused": 1, "added": 1, "alone": 2}
assert got == want, got

with tempfile.TemporaryDirectory() as d:
    def replay(name, lines):
        os.mkdir(f"{d}/{name}")
        with gzip.open(f"{d}/{name}/answers.tsv.gz", "wt") as f:
            f.write("sha\ttest\tboth\tasis\n" + "".join(f"{s}\t{t}\t{b}\trun\n" for s, t, b in lines))
        return f"{d}/{name}"

    shas = [c * 40 for c in "abcd"]
    with open(f"{d}/commits.tsv", "w") as f:
        f.write("sha\tparent\n" + "".join(f"{s}\tx\n" for s in shas))
    with open(f"{d}/times.tsv", "w") as f:
        f.write("A\t1.0\nB\t3.0\n")
    # The first and the last commit are not asked about, and would change every number.
    x = replay("x", [("a" * 10, "A", "skip"), ("b" * 10, "A", "skip"), ("b" * 10, "B", "skip")])
    y = replay("y", [("c" * 10, "A", "run"), ("c" * 10, "B", "run"), ("d" * 10, "B", "skip")])
    z = replay("z", [("b" * 10, "A", "skip"), ("b" * 10, "B", "run"), ("c" * 10, "A", "run"), ("c" * 10, "B", "run"), ("a" * 10, "A", "run")])
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        older.main([f"{d}/commits.tsv", f"{d}/times.tsv", "2-3", x, y, "--", z])
    assert "4 pairs" in out.getvalue() and "fitted 50.0%, nearer recording 12.5%, difference +37.5%" in out.getvalue() and "skips of fitted: 2, refused by the nearer recording: 1 (50.0%)" in out.getvalue(), out.getvalue()
    try:
        older.main([f"{d}/commits.tsv", f"{d}/times.tsv", "2-4", x, y, "--", z])
    except AssertionError as e:
        assert "nearer has no answers" in str(e), e
    else:
        raise SystemExit("a commit without answers went unnoticed")
print("ok")
