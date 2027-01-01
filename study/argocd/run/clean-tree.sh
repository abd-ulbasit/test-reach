#!/usr/bin/env bash
# Puts a clone of Argo CD back to its commit, apart from the programs in dist, and prints what it
# removed. Some tests build Helm charts inside the source tree and leave files there. The next tests
# copy the whole folder, so without this each of them would seem to depend on a file of another test.
#
#   clean-tree.sh CLONE
set -euo pipefail
git -C "$1" reset -q --hard
git -C "$1" clean -ffdx -e /dist
if left=$(git -C "$1" status --porcelain --ignored | grep -vxF '!! dist/') && [ -n "$left" ]; then
  echo "the source tree is still not clean: $left" >&2
  exit 1
fi
