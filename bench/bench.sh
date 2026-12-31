#!/bin/sh
# Builds the tool (or its stand-in) and the benchmark, then runs one mode: quick, full or flaky.
# Linux only for a real run: the recorder needs ptrace.
set -eu
mode=$1
cd "$(dirname "$0")/.."
mkdir -p bench/out/bin
# No commit stamps: they would differ between builds, and asking git over a mount is slow.
export GOFLAGS=-buildvcs=false CGO_ENABLED=0
work=${BENCH_WORK:-bench/out/work}
go build -o bench/out/bin/bench ./bench/cmd/bench
if [ "$mode" = flaky ]; then
	exec bench/out/bin/bench flaky -repo . -work "$work/flaky" -rounds "${ROUNDS:-30}"
fi
if [ -n "${FAKE:-}" ]; then
	go build -o bench/out/bin/reach ./bench/cmd/fakereach
	export REACH_FAKE="$FAKE"
else
	go build -o bench/out/bin/reach ./cmd/reach
fi
# ARGS holds further flags of "bench run", split on spaces on purpose.
exec bench/out/bin/bench run -repo . -mode "$mode" -reach bench/out/bin/reach -work "$work" \
	-par "${PAR:-2}" -round "${ROUND:-1}" -seed "${SEED:-0}" ${ARGS:-}
