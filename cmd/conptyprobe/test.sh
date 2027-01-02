#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
cd "$(dirname "$0")/../.."
mkdir -p results installed
export GOCACHE="$(go env GOCACHE)" # which is in $LOCALAPPDATA
LOCALAPPDATA=$(cygpath -w "$PWD/installed") ./install.sh || exit
INSTALLED=$(cygpath -w "$PWD/installed/raggedy-console")
export INSTALLED
[ -e /c/msys64/usr/bin/bash.exe ] && export MSYS_SHELLS='C:\msys64\usr\bin\bash.exe'
for try in none signal; do
	TRY=$try go test -count=1 -timeout 4m -v -run 'TestTry$' ./internal/shell > results/try-$try.txt 2>&1
done
grep -h "^TRY" results/try-none.txt | sort | uniq -c | head -50
cp results/try-none.txt results/tests.txt
