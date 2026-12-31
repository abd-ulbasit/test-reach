#!/bin/bash
# Describes Argo CD at the versions that the replay compares: each chosen commit and its parent.
#
#   snapshots.sh PART/PARTS OUT_DIR     (REACH: the reach program, SRC: a full clone of Argo CD)
#
# The programs are described as run/build.sh builds them: Argo CD's own flags (-N -l), without
# -cover, and with a fixed commit and date. Otherwise every version would differ everywhere.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
part=${1%/*} parts=${1#*/} out=$2
: "${REACH:?path of the reach program}" "${SRC:?folder with a clone of Argo CD}"
mkdir -p "$out"
export CGO_ENABLED=0 GOOS=linux GOFLAGS=-buildvcs=false

# Neighbours stay together, so that a part compiles only what changed from one version to the next.
awk -F'\t' 'NR > 1 { for (i = 1; i <= 2; i++) if (!seen[$i]++) print $i }' "$here/commits.tsv" > "$out/all.txt"
total=$(wc -l < "$out/all.txt")
awk -v p="$part" -v n="$parts" -v t="$total" 'int((NR - 1) * n / t) == p - 1' "$out/all.txt" > "$out/part.txt"
echo "$(wc -l < "$out/part.txt") of $total versions in part $part of $parts"

common=github.com/argoproj/argo-cd/v3/common
while read -r sha; do
	[ -s "$out/$sha.snap" ] && continue
	start=$(date +%s)
	git -C "$SRC" checkout -q --force "$sha"
	git -C "$SRC" clean -qfdx
	kubectl=$(cd "$SRC" && go list -m -f '{{.Version}}' k8s.io/client-go)
	"$REACH" snap -C "$SRC" -pkg ./cmd -test ./test/e2e \
		-buildflag '-gcflags=all=-N -l' \
		-ldflags "-X $common.version=0.0.0 -X $common.gitCommit=0 -X $common.gitTreeState=clean -X $common.buildDate=1970-01-01T00:00:00Z -X $common.kubectlVersion=$kubectl" \
		-settings "$here/settings.json" -cache "${CACHE:-$out/cache}" -o "$out/$sha.part"
	mv "$out/$sha.part" "$out/$sha.snap"
	echo "$sha $(($(date +%s) - start)) s $(wc -c < "$out/$sha.snap") bytes"
done < "$out/part.txt"
