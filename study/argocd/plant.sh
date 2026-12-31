#!/usr/bin/env bash
# The shell part of the planted-bug study (bench/cmd/plant).
#
#   plant.sh snap REACH ENV_FILE OUT    in the Argo CD checkout: the snapshot, with the flags
#                                       of snapshots.sh (MACHINE: name of the runner image)
#   plant.sh recordings RUN DIR         the recordings of an argocd-record run, one folder per
#                                       order: DIR/same and DIR/7  (GH_TOKEN, GITHUB_REPOSITORY)
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
case ${1:-} in
snap)
	reach=$2 envfile=$3 out=$4
	export GOOS=linux GOFLAGS="-buildvcs=false -modcacherw"
	. "$here/build-flags.sh"
	# The two facts that snapshots.sh states. Without them the outside servers of the settings
	# do not count as declared.
	K3S_VERSION=$(sed -n 's/^: "${K3S_VERSION:=\(.*\)}"$/\1/p' "$here/run/env.sh")
	# snapshots.sh cleans the checkout first, so it has no dist/ then. The programs that the
	# tests run are moved out of the way for the snapshot, which builds its own.
	if [ -d dist ]; then
		aside=$(mktemp -d "${out%/*}/aside.XXXXXX")
		mv dist "$aside/dist"
		trap 'mv "$aside/dist" dist; rmdir "$aside"' EXIT
	fi
	"$reach" snap -C "$PWD" -pkg ./cmd -test ./test/e2e \
		-buildflag "$GCFLAGS" -ldflags "$LDFLAGS" -envfile "$envfile" \
		-fact "k3s=${K3S_VERSION:?}" -fact "machine=${MACHINE:?for example ubuntu-24.04-arm}" \
		-settings "$here/settings.json" -cache "${CACHE:-${out%/*}/cache}" -o "$out"
	;;
recordings)
	run=$2 dir=$3
	for order in same 7; do
		mkdir -p "$dir/$order"
		gh run download -R "$GITHUB_REPOSITORY" "$run" -p "recorded-$order-*" -D "$dir/down-$order"
		for f in "$dir/down-$order"/*/recorded.tar.zst; do tar -C "$dir/$order" -xf "$f"; done
		rm -rf "$dir/down-$order"
		echo "order $order: $(find "$dir/$order" -mindepth 1 -maxdepth 1 -type d | wc -l) tests recorded"
	done
	;;
*)
	echo "usage: plant.sh snap REACH ENV_FILE OUT | recordings RUN DIR" >&2
	exit 2
	;;
esac
