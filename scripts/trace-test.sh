#!/bin/sh
# Builds reach and the test programs for Linux on this machine and runs the recorder's
# tests in a small container. Needs Docker. Extra arguments go to the test binary,
# for example: scripts/trace-test.sh -test.run Race
# TD_GO picks the toolchain the test programs are built with.
# ENGINE=container uses Apple's tool of that name instead of Docker.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
out=$root/.scratch/recorder
arch=${ARCH:-arm64}
export GOTOOLCHAIN=go1.27.5 GOOS=linux GOARCH="$arch" CGO_ENABLED=0
tdgo=${TD_GO:-go1.27.5}
mkdir -p "$out/bin/td"

(cd "$root" && go test ./internal/trace/isa ./internal/trace/walk ./internal/trace/book >/dev/null 2>&1) ||
	(cd "$root" && GOOS='' GOARCH='' go test -p 2 ./internal/trace/isa ./internal/trace/walk ./internal/trace/book)
# Other parts of reach may be half written. Then build it with the recorder's commands only.
build_recorder_only() {
	echo "cmd/reach does not build as a whole: building it with arm, record and mark only" >&2
	sed '/return \[\]command{/,/^\t}$/c\
	return []command{{"arm", "", runArm}, {"record", "", runRecord}, {"mark", "", runMark}}' \
		"$root/cmd/reach/main.go" >"$out/main.go"
	echo 'package main' >"$out/empty.go"
	map="\"$root/cmd/reach/main.go\":\"$out/main.go\""
	for f in "$root"/cmd/reach/*.go; do
		case ${f##*/} in main.go | arm.go | record.go | mark.go) ;; *) map="$map,\"$f\":\"$out/empty.go\"" ;; esac
	done
	echo "{\"Replace\":{$map}}" >"$out/overlay.json"
	go build -p 2 -overlay "$out/overlay.json" -o "$out/bin/reach" ./cmd/reach
}
(cd "$root" && { go build -p 2 -o "$out/bin/reach" ./cmd/reach 2>/dev/null || build_recorder_only; } && go test -c -p 2 -o "$out/bin/trace.test" ./internal/trace)
(cd "$root" && GOOS='' GOARCH='' go test -p 2 ./internal/trace/arm)
(
	cd "$root/internal/trace/testdata"
	export GOTOOLCHAIN="$tdgo"
	for p in straight race child forker server timer env lines files conn asm sig reexec held types srv restarts watch preempt silent door typelist entries orphan; do
		go build -p 2 -o "$out/bin/td/$p" "./$p"
	done
	# "go tool covdata" would compile itself inside the small container: build it here.
	go build -p 2 -o "$out/bin/td/covdata" cmd/covdata
	go build -p 2 -ldflags=-s -o "$out/bin/td/stripped" ./straight
	go build -p 2 -cover -coverpkg=all -gcflags=all=-l -o "$out/bin/td/big" ./big
)
if [ "$arch" != arm64 ]; then
	echo "built for $arch; ptrace tests only run on the native processor"
	exit 0
fi
case ${ENGINE:-docker} in
container) run="container run --memory 1g --cpus 4" ;;
*) run="docker run --memory 700m --cpus 2 --cap-add SYS_PTRACE" ;;
esac
# $run is several words on purpose.
# shellcheck disable=SC2086
$run --rm --name "reach-trace-test-$$" -v "$root:/w" -w /w/internal/trace golang:1.26-trixie \
	env REACH_BIN=/w/.scratch/recorder/bin/reach REACH_TD=/w/.scratch/recorder/bin/td \
	/w/.scratch/recorder/bin/trace.test -test.timeout 5m "$@"
