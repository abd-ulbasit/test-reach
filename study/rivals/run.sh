#!/bin/bash
# Runs four free test-selection tools on a toy project and saves what each one printed.
# Needs git, docker and python3. Usage: study/rivals/run.sh [output folder]
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "${1:-$here/../../results/rivals}"
out=$(cd "${1:-$here/../../results/rivals}" && pwd)
# Under the repository and not in /tmp: some docker setups on macOS share only the home folder.
work=$here/.work
image=golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e
rm -rf "$work"
mkdir -p "$work/src" "$work/bin" "$work/proxy"

fetch() { # name repository commit
	git init -q "$work/src/$1"
	git -C "$work/src/$1" fetch -q --depth 1 "https://github.com/$2" "$3"
	git -C "$work/src/$1" checkout -q FETCH_HEAD
	echo "$1 github.com/$2 $(git -C "$work/src/$1" rev-parse HEAD)" >>"$out/versions.txt"
}
: >"$out/versions.txt"
fetch test-impact forgecart/test-impact 85954306d829e24f32707090499c238352cf60be
fetch ivan-gotia ivanvanderbyl/gotia 9e7959e22e648524c92a64b5a26e867125e3a744
fetch meim-gotia meimingqi222/gotia 239956b97f0cecc6b047386702ed2ba559c7c2b1
fetch smates dotneet/smates 3cfee83e1a2e82751b20c984f222d0693b29b076
echo "image $image" >>"$out/versions.txt"

# Building may download modules. The experiment below has no network.
docker run --rm -v "$work:/work" -e GOTOOLCHAIN=local -e GOFLAGS=-buildvcs=false "$image" bash -ec '
	cd /work/src/test-impact && go build -o /work/bin/testimpact ./cmd/testimpact
	cd /work/src/ivan-gotia && go build -o /work/bin/igotia ./cmd/gotia
	cd /work/src/meim-gotia && go build -o /work/bin/mgotia .
	cd /work/src/smates && go build -o /work/bin/smates ./cmd/smates
	go version' >>"$out/versions.txt"

python3 -I "$here/mkproxy.py" "$work/proxy"

# built: the server test compiles the server itself. prebuilt: the server is compiled before the tests.
# linked: a control, see experiment.sh.
for scenario in built prebuilt linked; do
	rm -rf "${out:?}/$scenario"
	mkdir -p "$out/$scenario"
	docker run --rm --network none --cpus 1 --memory 1g \
		-v "$here:/study:ro" -v "$work/bin:/bin2:ro" -v "$work/proxy:/proxy:ro" -v "$out/$scenario:/out" \
		"$image" bash /study/experiment.sh "$scenario"
done
