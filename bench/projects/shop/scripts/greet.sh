#!/bin/sh
# Builds a small program into the folder of the test and runs it.
set -e
go build -o "$1/greet" ./tools/greet
"$1/greet"
