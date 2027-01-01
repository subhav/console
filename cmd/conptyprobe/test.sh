#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
cd "$(dirname "$0")/../.."
mkdir -p results conpty
go run ./internal/conpty/fetch conpty || exit
CONPTY_DIR=$(cygpath -w "$PWD/conpty")
export CONPTY_DIR
go vet ./internal/... ./cmd/conptyprobe || exit
go test -timeout 5m -v ./internal/conpty ./internal/pager ./internal/shell > results/tests.txt 2>&1
status=$?
grep -E '^ *(--- FAIL|ok|FAIL|panic)' results/tests.txt
exit $status
