#!/bin/bash
# Describes etcd at the versions that the replay compares: each chosen commit and its parent.
#
#   snapshots.sh PART/PARTS OUT_DIR     (REACH: the reach program, MERGE: study/etcd/merge built,
#                                        SRC: a clone of etcd, MACHINE: name of the machine image
#                                        that the tests run on)
#
# SRC must be the folder that the tests are recorded in, or no path would match.
#
# The programs are described as record.sh builds them: without C, -trimpath and -buildvcs=false
# (reach snap always sets those two), the servers and tools without tags and the two test programs
# with -tags=e2e. reach snap takes one set of tags, so there are two calls, and merge joins them.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$2
: "${REACH:?path of the reach program}" "${MERGE:?path of the merge program}" "${SRC:?folder with a clone of etcd}" "${MACHINE:?for example ubuntu-24.04-arm}"
mkdir -p "$out"
out=$(cd "$out" && pwd)
export CGO_ENABLED=0

COMMITS=../etcd/commits.tsv "$here/../argocd/part.sh" "$1" > "$out/part.txt"
echo "$(wc -l < "$out/part.txt") versions in part $1"

snapshot() { # $1 output, rest: the programs
	local to=$1; shift
	"$REACH" snap -C "$SRC" "$@" -envfile "$here/start-env.txt" -fact "machine=$MACHINE" \
		-settings "$here/settings.json" -cache "${CACHE:-$out/cache}" -o "$to"
}

while read -r sha; do
	[ -s "$out/$sha.snap" ] && continue
	start=$(date +%s)
	git -C "$SRC" checkout -q --force "$sha"
	git -C "$SRC" clean -qfdx
	snapshot "$out/$sha.plain" -pkg ./server -pkg ./etcdctl -pkg ./etcdutl
	snapshot "$out/$sha.tagged" -tags e2e -test ./tests/e2e -test ./tests/common
	"$MERGE" -o "$out/$sha.part" "$out/$sha.plain" "$out/$sha.tagged"
	mv "$out/$sha.part" "$out/$sha.snap"
	rm "$out/$sha.plain" "$out/$sha.tagged"
	echo "$sha $(($(date +%s) - start)) s $(wc -c < "$out/$sha.snap") bytes"
done < "$out/part.txt"
