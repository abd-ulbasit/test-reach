"""Checks net.py on answers made by hand: python3 study/argocd/net_test.py"""
import contextlib, gzip, io, os, tempfile

import net

seconds = {"A": 10.0, "B": 30.0, "C": 60.0}
# x: 10 + 20 = 30 of 100. y: 100 + 60 = 160, so as before is faster. z: nothing runs.
got = net.net({"x": {"A"}, "y": {"A", "B", "C"}, "z": set()}, seconds, 20.0)
want = {"skipped": 1 - 110 / 300, "always": 190 / 300, "choose": 1 - 130 / 300, "faster": 2, "need": 1 - 100 / 160}
assert all(abs(got[k] - want[k]) < 1e-9 for k in want) and got.keys() == want.keys(), got

with tempfile.TemporaryDirectory() as d:
    def replay(name, lines):
        os.mkdir(f"{d}/{name}")
        with gzip.open(f"{d}/{name}/answers.tsv.gz", "wt") as f:
            f.write("sha\ttest\tboth\tasis\n" + "".join(f"{s}\t{t}\t{b}\trun\n" for s, t, b in lines))
        return f"{d}/{name}"

    with open(f"{d}/times.tsv", "w") as f:
        f.write("A\t1.0\nB\t3.0\n")
    x = replay("x", [("1", "A", "run"), ("2", "A", "skip")])
    y = replay("y", [("1", "B", "skip"), ("2", "B", "skip")])
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        net.main("2", f"{d}/times.tsv", x, y)
    assert "2 commits, 2 tests" in out.getvalue() and "skipped:                                   87.5%" in out.getvalue() and "62.5% (faster on 2 commits)" in out.getvalue(), out.getvalue()
    for bad, text in (((x,), "2 answers for 2 commits and 2 tests"), ((x, x, y), "is there twice")):
        try:
            net.main("2", f"{d}/times.tsv", *bad)
        except AssertionError as e:
            assert text in str(e), e
        else:
            raise SystemExit(f"went unnoticed: {text}")
print("ok")
