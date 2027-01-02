#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here. On this branch, that's only conhostprobe.
cd "$(dirname "$0")/../.."
mkdir -p results
go vet ./cmd/conhostprobe || exit
go run ./cmd/conhostprobe "$(cygpath -w "$PWD/results")" > results/tests.txt 2>&1
status=$?
cat results/tests.txt
exit $status
