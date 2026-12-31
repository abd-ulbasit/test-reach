#!/bin/bash
# Lists the versions that one part of the replay needs: the recorded one, which is the newest, and
# each of the part's commits with its parent. Neighbours stay together, so that a part compiles
# only what changed from one version to the next.
#
#   part.sh PART/PARTS     (split as the replay does it, see readCommits; COMMITS: commits.tsv or
#                          commits-2.tsv)
set -euo pipefail
awk -F'\t' -v p="${1%/*}" -v n="${1#*/}" '
	NR > 1 { sha[NR-2] = $1; parent[NR-2] = $2 }
	function add(v) { if (!seen[v]++) print v }
	END {
		add(sha[0])
		for (k = 0; k < NR-1; k++) if (int(k * n / (NR-1)) == p - 1) { add(sha[k]); add(parent[k]) }
	}' "$(dirname "$0")/${COMMITS:-commits.tsv}"
