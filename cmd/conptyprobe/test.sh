#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here. On this branch, that's only conhostprobe.
cd "$(dirname "$0")/../.."
mkdir -p results
go generate ./internal/conpty || exit
go vet ./cmd/conhostprobe || exit
go build -o results/probe.exe ./cmd/conhostprobe || exit
results/probe.exe -speed "$(cygpath -w "$PWD/results")" "$(cygpath -w "$PWD/internal/conpty/amd64")" 2>&1 | tee results/tests.txt
rm results/probe.exe
