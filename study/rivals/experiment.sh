#!/bin/bash
# Runs inside the container, started by run.sh. Records the toy once, then asks every tool
# what each change selects. Everything a command prints goes to a file in /out.
set -euo pipefail
scenario=$1
export GOTOOLCHAIN=local GOPROXY=file:///proxy GOSUMDB=off GOCACHE=/go/bc HOME=/root
git config --global user.name toy
git config --global user.email toy@example.com
git config --global init.defaultBranch main

failed=0
# The container runs as root; whoever started it must be able to read the output.
trap 'chmod -R a+rX /out' EXIT
save() { # file, then the command; the file ends with the exit code
	local file=$1 code=0
	shift
	{ echo "\$ $*"; "$@" 2>&1 || code=$?; echo "exit: $code"; } >"/out/$file"
	[ "$code" = 0 ] || { echo "FAILED ($code) $scenario/$file"; cat "/out/$file"; failed=1; }
}

cp -r /study/toy /w
if [ "$scenario" = prebuilt ]; then
	cp /w/app/e2e_prebuilt_test.go.in /w/app/e2e/e2e_test.go
fi
rm /w/app/e2e_prebuilt_test.go.in
# A control for one tool: the same as built, but the e2e test binary also links a package of the toy,
# so that it has coverage data of its own.
if [ "$scenario" = linked ]; then
	sed -i 's#^\t"testing"$#\t"testing"\n\n\t_ "toy/app/calc"#' /w/app/e2e/e2e_test.go
	grep -q 'toy/app/calc' /w/app/e2e/e2e_test.go
fi
server() { if [ "$scenario" = prebuilt ]; then (cd /w/app && go build -o /tmp/prebuilt ./cmd/server); fi; }
cd /w/app
go mod tidy >/dev/null 2>&1
cd /w
printf '.testimpact/\n.smates/\n' >.gitignore
git init -q
git add -A
git commit -qm base
server

cd app; save base-tests.txt go test -count=1 -v ./...; cd ..
save record-smates-init.txt timeout 100 /bin2/smates init
sed -i 's/^\( *\)runner: go$/\1runner: go\n\1granularity: func/' smates.yml
git add -A
git commit -qm cfg
base=$(git rev-parse HEAD)

mkdir -p .testimpact
save record-testimpact.txt timeout 600 /bin2/testimpact record -module app -out .testimpact/s.gz
save record-testimpact-merge.txt timeout 100 /bin2/testimpact merge -out .testimpact/m.gz .testimpact/s.gz
cd app; save record-meim-gotia.txt timeout 600 /bin2/mgotia record; cd ..
save record-smates.txt timeout 600 /bin2/smates run --all

changes="library-bump server-code testdata-file"
# Only the server change asks a different question in the other two scenarios.
if [ "$scenario" != built ]; then changes=server-code; fi
for change in $changes; do
	git checkout -q -B "$change" "$base"
	case $change in
	library-bump) (cd app && sed -i 's/lib v1.0.0/lib v1.1.0/' go.mod && GOFLAGS=-mod=mod go mod tidy >/dev/null 2>&1) ;;
	server-code) sed -i 's/return "hello"/s := "hel"; return s + "lo"/' app/greet/greet.go ;;
	testdata-file) echo two >app/e2e/testdata/cases/b.txt ;;
	esac
	git add -A
	git commit -qm "$change"
	server
	git diff HEAD~1 >"/out/$change.diff"
	save "$change-testimpact.txt" timeout 300 /bin2/testimpact plan -module app -map .testimpact/m.gz -out .testimpact/p.json
	cp .testimpact/p.json "/out/$change-testimpact-plan.json"
	cd app
	save "$change-ivan-gotia.txt" timeout 300 /bin2/igotia plan --base "$base"
	save "$change-meim-gotia.txt" timeout 300 /bin2/mgotia test -list
	cd ..
	save "$change-smates.txt" timeout 300 /bin2/smates select --explain
done
exit "$failed"
