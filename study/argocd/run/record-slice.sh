#!/usr/bin/env bash
# Records a list of tests, each with fresh servers.
#
#   record-slice.sh LIST.tsv PART/PARTS ORDER OUT_DIR     ORDER: same, or a number to shuffle by
#
# recorded.tsv holds: test, result under the recorder, seconds with the start of the servers.
set -euo pipefail
. "$(dirname "$0")/env.sh"
list=$1 part=${2%/*} parts=${2#*/} order=$3 out=$4
mkdir -p "$out"
out=$(cd "$out" && pwd)
cut -f2 "$list" > "$out/list.txt"
if gone=$("$SRC/dist/e2e.test" -test.list . | sort | comm -13 - <(sort "$out/list.txt")) && [ -n "$gone" ]; then
  echo "this version of Argo CD does not have these tests: $gone" >&2
  exit 1
fi
if [ "$order" != same ]; then
  shuf --random-source=<(yes "$order") "$out/list.txt" > "$out/shuffled.txt"
  mv "$out/shuffled.txt" "$out/list.txt"
fi
awk -v p="$part" -v n="$parts" 'NR % n == p - 1' "$out/list.txt" > "$out/part.txt"
echo "$(wc -l < "$out/part.txt") of $(wc -l < "$out/list.txt") tests in part $part of $parts, order $order"
while read -r name; do
  t0=$(date +%s)
  timeout -k 30 15m "$RUN_DIR/record-one.sh" "$name" "$out" > "$out/$name.recorder.log" 2>&1 < /dev/null || echo "recorder ended with $?" >> "$out/$name.recorder.log"
  [ ! -f "$out/$name.left-behind" ] || sed "s/^/before $name: /" "$out/$name.left-behind"
  status=$(cat "$out/$name.status" 2>/dev/null || echo broken)
  printf '%s\t%s\t%d\n' "$name" "$status" $(($(date +%s) - t0)) | tee -a "$out/recorded.tsv"
done < "$out/part.txt"
cut -f2 "$out/recorded.tsv" | sort | uniq -c
