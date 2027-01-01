#!/bin/sh
# Runs the probe on Windows, from WSL, and leaves what it found in conpty.txt here.
# It takes a few minutes. It downloads Microsoft's ConPTY package (3 MB) from
# nuget.org, keeps everything in a temporary folder, and removes that.
set -e
cd "$(dirname "$0")/../.."
temp=$(wslpath "$(cmd.exe /d /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")
dir=$(mktemp -d "$temp/conptyprobe-XXXXXX")
trap 'rm -rf "$dir"' EXIT
GOOS=windows GOARCH=amd64 go build -o "$dir/probe.exe" ./cmd/conptyprobe
cp internal/shell/server.ps1 "$dir"
(cd "$dir" && ./probe.exe)
cp "$dir/conpty.txt" .
echo "Wrote $PWD/conpty.txt"
