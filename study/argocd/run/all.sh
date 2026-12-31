#!/usr/bin/env bash
# From nothing to two runs of the slice on a throwaway ubuntu-24.04-arm runner with Go 1.27.5.
set -euo pipefail
. "$(dirname "$0")/env.sh"
"$RUN_DIR/fetch.sh"
"$RUN_DIR/build.sh"
"$RUN_DIR/setup.sh"
"$RUN_DIR/up.sh"
"$RUN_DIR/run-slice.sh" "$RUN_DIR/slice-list.tsv" "$WORK/slice.tsv"
"$RUN_DIR/run-slice.sh" "$RUN_DIR/slice-list.tsv" "$WORK/slice-run2.tsv"
"$RUN_DIR/down.sh"
