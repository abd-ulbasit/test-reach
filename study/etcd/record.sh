#!/bin/bash
# Records etcd's own end-to-end tests. Every test starts its own servers, so each one gets a
# recording of its own.
#
#   record.sh PART/PARTS OUT_DIR     (REACH: the reach program, SRC: a clone of etcd)
#
# Before every run, plain and recorded, the clone is put back: all that git does not track goes,
# apart from bin/. So no test finds what another one left in the source tree.
#
# Each test runs plain once and recorded once. results.tsv holds: package, test, plain result and
# time, recorded result and time. A test that is skipped or fails keeps no recording.
#
# start-env.txt is the whole environment of the tests. "reach snap -envfile" gets the same file.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
part=${1%/*} parts=${1#*/} out=$2
: "${REACH:?path of the reach program}" "${SRC:?folder with a clone of etcd}"
limit=${LIMIT:-300}
mkdir -p "$out/rec" "$out/logs" "$(sed -n 's/^HOME=//p' "$here/start-env.txt")"
export CGO_ENABLED=0

build() { # $1 output, rest as for go build
	local to=$1; shift
	(cd "$SRC" && go build -trimpath -buildvcs=false -o "$to" "$@")
}
plain=$SRC/bin armed=$SRC/bin/armed # git ignores this folder
mkdir -p "$plain" "$armed"
for p in server:etcd etcdctl:etcdctl etcdutl:etcdutl; do
	build "$plain/${p#*:}" "./${p%%:*}"
done
for p in e2e common; do
	(cd "$SRC" && go test -c -trimpath -buildvcs=false -tags=e2e -o "$plain/$p.test" "./tests/$p")
done
for p in etcd etcdctl etcdutl e2e.test common.test; do
	"$REACH" arm "$plain/$p" -o "$armed/$p"
done

for p in e2e common; do
	(cd "$SRC/tests/$p" && "$plain/$p.test" -test.list '.*' | grep '^Test' | sed "s/^/$p	/")
done | awk -v p="$part" -v n="$parts" 'NR % n == p - 1' > "$out/tests.tsv"
echo "$(wc -l < "$out/tests.tsv") tests in part $part of $parts"

run() { # $1 package, $2 test, $3 folder of programs, $4 log, rest: what to put in front
	local pkg=$1 name=$2 bin=$3 log=$4 code=0; shift 4
	(cd "$SRC/tests/$pkg" && timeout -k 10 "$limit" env -i $(cat "$here/start-env.txt") "$@" "$bin/$pkg.test" -test.v -test.run "^$name\$" -bin-dir "$bin") < /dev/null > "$log" 2>&1 || code=$?
	if [ $code -ne 0 ]; then echo "fail-$code"; elif grep -q "^--- SKIP: $name " "$log"; then echo skip; else echo pass; fi
}
# Some tests start etcd without --data-dir, which leaves a data folder in the source tree.
clean() { git -C "$SRC" clean -ffdxq -e /bin; }
while IFS=$'\t' read -r pkg name; do
	clean
	t0=$(date +%s%N)
	a=$(run "$pkg" "$name" "$plain" "$out/logs/$pkg.$name.plain.log")
	t1=$(date +%s%N)
	rec=$out/rec/$pkg.$name
	clean
	b=$(run "$pkg" "$name" "$armed" "$out/logs/$pkg.$name.recorded.log" "$REACH" record -o "$rec" -C "$SRC" -name "$pkg/$name" --)
	t2=$(date +%s%N)
	[ "$b" = pass ] || rm -rf "${rec:?}"
	printf '%s\t%s\t%s\t%d\t%s\t%d\n' "$pkg" "$name" "$a" $(((t1 - t0) / 1000000)) "$b" $(((t2 - t1) / 1000000)) | tee -a "$out/results.tsv"
	pkill -9 -f "$SRC/bin" || true
done < "$out/tests.tsv"
awk -F'\t' '{a[$3]++; b[$5]++; p+=$4; r+=$6} END {for (k in a) print "plain", k, a[k]; for (k in b) print "recorded", k, b[k]; print "plain s", p/1000, "recorded s", r/1000}' "$out/results.tsv"
