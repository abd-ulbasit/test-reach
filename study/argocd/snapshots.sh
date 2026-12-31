#!/bin/bash
# Describes Argo CD at the versions that the replay compares: each chosen commit and its parent.
#
#   snapshots.sh PART/PARTS OUT_DIR     (REACH: the reach program, SRC: a full clone of Argo CD,
#                                        MACHINE: name of the machine image that the tests run on)
#
# SRC must be the folder that the tests are recorded in, or no path would match.
#
# The programs are described as run/build.sh builds them, see build-flags.sh.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$2
: "${REACH:?path of the reach program}" "${SRC:?folder with a clone of Argo CD}"
mkdir -p "$out"
out=$(cd "$out" && pwd)
"$here/run/start-env.sh" > "$out/start-env.txt"
export GOOS=linux GOFLAGS=-buildvcs=false

"$here/part.sh" "$1" > "$out/part.txt"
echo "$(wc -l < "$out/part.txt") versions in part $1"
K3S_VERSION=$(sed -n 's/^: "${K3S_VERSION:=\(.*\)}"$/\1/p' "$here/run/env.sh")

while read -r sha; do
	[ -s "$out/$sha.snap" ] && continue
	start=$(date +%s)
	git -C "$SRC" checkout -q --force "$sha"
	git -C "$SRC" clean -qfdx
	cd "$SRC"
	. "$here/build-flags.sh"
	"$REACH" snap -C "$SRC" -pkg ./cmd -test ./test/e2e \
		-buildflag "$GCFLAGS" -ldflags "$LDFLAGS" -envfile "$out/start-env.txt" \
		-fact "k3s=${K3S_VERSION:?}" -fact "machine=${MACHINE:?for example ubuntu-24.04-arm}" \
		-settings "$here/settings.json" -cache "${CACHE:-$out/cache}" -o "$out/$sha.part"
	mv "$out/$sha.part" "$out/$sha.snap"
	echo "$sha $(($(date +%s) - start)) s $(wc -c < "$out/$sha.snap") bytes"
done < "$out/part.txt"
