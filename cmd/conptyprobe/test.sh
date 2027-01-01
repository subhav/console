#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
cd "$(dirname "$0")/../.."
mkdir -p results conpty
go run ./internal/conpty/fetch conpty || exit
go build -ldflags=-H=windowsgui -o conpty/console.exe ./cmd/console || exit
go build -tags nowails -o conpty/console.com ./cmd/console || exit
CONPTY_DIR=$(cygpath -w "$PWD/conpty")
export CONPTY_DIR
go vet ./... || exit
go test -timeout 5m -v ./internal/conpty ./internal/pager ./internal/lines ./internal/vt ./internal/conformance ./internal/shell ./cmd/console ./cmd/console/host > results/tests.txt 2>&1
status=$?
powershell -NoProfile -ExecutionPolicy Bypass -File cmd/conptyprobe/window.ps1 "$CONPTY_DIR\\console.exe" "$(cygpath -w "$PWD/results")" > results/window.txt 2>&1
grep -E '^ *(--- FAIL|ok|FAIL|panic)' results/tests.txt
exit $status
