#!/usr/bin/env bash
# The whole environment that servers and tests start with, one NAME=value per line. Everything
# else is set by the scripts here. git, helm and kustomize may read any variable, so with the
# environment of the machine that runs this, no recording would fit the next one.
# ../snapshots.sh gives the same list to "reach snap".
#
# The scripts run as root, so the folder must belong to whoever runs them and nobody else may
# write there: sudo install -d -m 755 -o "$USER" /opt/reach-study
cat <<END
CLEAN=1
HOME=/root
LANG=C.UTF-8
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
REACH=/opt/reach-study/reach
SRC=/opt/reach-study/argo-cd
WORK=/opt/reach-study/work
END
