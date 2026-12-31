#!/bin/sh
# Builds the tool (or its stand-in) and the benchmark, then runs one mode: quick, full, flaky or merge.
# Linux only for a real run: the recorder needs ptrace. It needs only Go and a shell.
set -eu
mode=$1
cd "$(dirname "$0")/.."
mkdir -p out/bin
# No commit stamps: they would differ between builds, and asking git over a mount is slow.
export GOFLAGS=-buildvcs=false CGO_ENABLED=0
work=${BENCH_WORK:-/tmp/reach-bench}
go build -o out/bin/bench ./bench/cmd/bench
if [ "$mode" = flaky ]; then
	exec out/bin/bench flaky -repo . -work "$work/flaky" -rounds "${ROUNDS:-30}"
fi
if [ "$mode" = merge ]; then
	# PARTS holds the results folders of the parts, split on spaces on purpose.
	exec out/bin/bench merge -repo . ${PARTS:-}
fi
if [ -n "${FAKE:-}" ]; then
	go build -o out/bin/reach ./bench/cmd/fakereach
	export REACH_FAKE="$FAKE"
else
	go build -o out/bin/reach ./cmd/reach
fi
# ARGS holds further flags of "bench run", split on spaces on purpose.
exec out/bin/bench run -repo . -mode "$mode" -reach out/bin/reach -work "$work" \
	-par "${PAR:-2}" -round "${ROUND:-1}" -seed "${SEED:-0}" -part "${PART:-1/1}" ${ARGS:-}
