"""Picks the newest 60 changes of etcd's main branch up to the recorded version.

usage: select.py ETCD_CLONE SHA > commits.tsv     (ETCD in .github/workflows/etcd-record.yml)

etcd runs its end-to-end tests in Prow, not in GitHub Actions. The jobs are in
kubernetes/test-infra, config/jobs/etcd/etcd-presubmits.yaml (read at commit 8535f2a908, the last
one before the recorded version). pull-etcd-e2e-amd64, -386 and -arm64 all say "always_run: true"
and have no run_if_changed or skip_if_only_changed. So no path is left out, and every change
counts, a change of text or of CI files too.

etcd merges pull requests with merge commits. So the first parent is followed: each step is one
merged pull request, or one commit pushed straight to main, and it is compared with main as it was
before. Commits inside a pull request's branch are not counted on their own.
"""
import datetime, fnmatch, subprocess, sys

COUNT = 60
MODULES = ("go.mod", "go.sum", "go.work", "go.work.sum")  # in any folder
# Generated from the module files: a list of the licences of the libraries.
LICENCES = "bill-of-materials.json"
TEXT_OR_CI = ["*.md", ".github/*", "CHANGELOG/*", "Documentation/*", "logos/*", "LICENSE", "DCO", "OWNERS", "*/OWNERS", "OWNERS_ALIASES", ".gitignore"]


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], check=True, capture_output=True, text=True).stdout


def kind(files):
    """code: something else than text, CI and module files. library: module files and none of
    that. code+library: both, with a go.mod. other: neither."""
    code, modules = [], []
    for f in files:
        name = f.rsplit("/", 1)[-1]
        if name in MODULES:
            modules.append(name)
        elif f != LICENCES and not any(fnmatch.fnmatchcase(f, p) for p in TEXT_OR_CI):  # "*" crosses "/"
            code.append(f)
    if not code:
        return "library" if modules else "other"
    return "code+library" if "go.mod" in modules else "code"


def title(repo, sha):
    subject, _, body = git(repo, "log", "-1", "--format=%s%n%b", sha).partition("\n")
    lines = [l for l in body.split("\n") if l.strip()]
    if subject.startswith("Merge pull request ") and lines:
        subject = f"{lines[0]} ({subject.split()[3]})"
    return " ".join(subject.split())


def main(repo, newest):
    print("sha", "parent", "date", "kind", "files", "title", sep="\t")
    sha = git(repo, "rev-parse", newest + "^{commit}").strip()
    for _ in range(COUNT):
        parent = git(repo, "rev-parse", sha + "^1").strip()
        files = [f for f in git(repo, "diff", "--name-only", "--no-renames", "-z", parent, sha).split("\0") if f]
        when = datetime.datetime.fromtimestamp(int(git(repo, "log", "-1", "--format=%ct", sha)), datetime.timezone.utc)
        print(sha, parent, when.strftime("%Y-%m-%dT%H:%M:%SZ"), kind(files), len(files), title(repo, sha), sep="\t")
        sha = parent


main(*sys.argv[1:])
