"""Picks 100 Argo CD commits that its own path filter still tests end to end: the newest ones, or
the newest after the first SKIP of them.

usage: select.py COMMITS.tsv FILES_DIR [SKIP] > commits.tsv
The filter is the "e2e" list in .github/workflows/ci-build.yaml at the newest commit. The last pattern that matches a path wins.
"""
import re, sys

FILTER = ["**", "!ui/**", "!**.md", "!**/*.md", "!docs/**", "!.github/**", ".github/workflows/ci-build.yaml",
          "!notifications_catalog/**", "!examples/**", "!renovate-presets/**", "!renovate.json", "!sonar-project.properties",
          "!CODEOWNERS", "!OWNERS", "ui/embed.go", "ui/dist/app/gitkeep", "ui/dist/app/assets/images/resources/.gitkeep"]

def regex(p):
    out = ""
    for part in re.split(r"(\*\*/|\*\*|\*)", p):
        out += {"**/": "(?:.*/)?", "**": ".*", "*": "[^/]*"}.get(part, re.escape(part))
    return re.compile(out + r"\Z")

RULES = [(p.startswith("!"), regex(p.lstrip("!"))) for p in FILTER]

def tested(path):
    hit = False
    for negative, r in RULES:
        if r.match(path):
            hit = not negative
    return hit

def kind(title, files):
    code = [f for f in files if f not in ("go.mod", "go.sum", "gitops-engine/go.mod", "gitops-engine/go.sum")]
    if not code:
        return "library"
    return "code+library" if any(f in ("go.mod", "gitops-engine/go.mod") for f in files) else "code"

def main(commits, folder, skip=0):
    seen = chosen = 0
    skip = int(skip)
    print("sha", "parent", "date", "kind", "files", "title", sep="\t")
    known, order = {}, []
    for line in open(commits):
        sha, parent, date, _, title = line.rstrip("\n").split("\t")
        known[sha] = (parent, date, title)
        order.append(sha)
    sha = order[0]
    while chosen < skip + 100:  # follow the first parent, so a merged branch counts as one change
        parent, date, title = known[sha]
        files = set()
        for l in open(f"{folder}/{sha}.files"):
            files.update(x for x in l.rstrip("\n").split("\t")[1:] if x)
        seen += 1
        if any(tested(f) for f in files):
            chosen += 1
            if chosen > skip:
                print(sha, parent, date, kind(title, files), len(files), title, sep="\t")
        sha = parent
    print(f"{seen} commits looked at, {chosen - skip} chosen", file=sys.stderr)

main(*sys.argv[1:])
