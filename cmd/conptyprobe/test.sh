#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
set -e
cd "$(dirname "$0")/../.."
mkdir -p results
go vet ./cmd/conptyprobe
go build -o results/probe.exe ./cmd/conptyprobe
cp internal/shell/server.ps1 results
(cd results && ./probe.exe)
rm results/probe.exe results/server.ps1
