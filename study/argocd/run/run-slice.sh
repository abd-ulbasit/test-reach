#!/usr/bin/env bash
# Runs every test in a list, one process each, and writes a TSV: file, test, result, seconds.
#   run-slice.sh [--fresh] [LIST] [OUT]
# --fresh restarts all servers before each test. Without it, servers must already be up.
set -euo pipefail
[ "${CLEAN:-}" = 1 ] || exec sudo env -i $("$(dirname "$0")/start-env.sh") bash "$(realpath "$0")" "$@"
. "$(dirname "$0")/env.sh"
fresh=0 down=0; if [ "${1:-}" = --fresh ]; then fresh=1; shift; fi
LIST=${1:-$RUN_DIR/slice-list.tsv}
OUT=${2:-$WORK/slice.tsv}
mkdir -p "$WORK/logs/tests"
printf 'file\ttest\tresult\tseconds\n' > "$OUT"
while IFS=$'\t' read -r file name; do
  log="$WORK/logs/tests/$name.log"
  if [ "$fresh" = 1 ]; then
    "$RUN_DIR/down.sh" < /dev/null
    if ! "$RUN_DIR/up.sh" > "$WORK/logs/tests/$name.up.log" 2>&1 < /dev/null; then
      printf '%s\t%s\tsetup-failed\t0\n' "$file" "$name" | tee -a "$OUT"
      down=$((down + 1))
      if [ "$down" = 3 ]; then echo "servers did not start three times in a row"; tail -40 "$WORK/logs/tests/$name.up.log"; exit 1; fi
      continue
    fi
    down=0
  fi
  t0=$(date +%s.%N); rc=0
  timeout 8m "$RUN_DIR/run-one.sh" "$name" > "$log" 2>&1 < /dev/null || rc=$?
  t1=$(date +%s.%N)
  if grep -q "^--- SKIP: $name " "$log"; then res=skip
  elif [ "$rc" = 0 ] && grep -q "^--- PASS: $name " "$log"; then res=pass
  else res=fail; fi
  if [ "$fresh" = 1 ]; then cp "$WORK/logs/servers.log" "$WORK/logs/tests/$name.servers.log"; fi
  printf '%s\t%s\t%s\t%.1f\n' "$file" "$name" "$res" "$(echo "$t1 - $t0" | bc)" | tee -a "$OUT"
done < "$LIST"
cut -f3 "$OUT" | tail -n +2 | sort | uniq -c
