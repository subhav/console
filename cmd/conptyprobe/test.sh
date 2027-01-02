#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
cd "$(dirname "$0")/../.."
mkdir -p results installed
export GOCACHE="$(go env GOCACHE)" # which is in $LOCALAPPDATA
LOCALAPPDATA=$(cygpath -w "$PWD/installed") ./install.sh || exit
INSTALLED=$(cygpath -w "$PWD/installed/raggedy-console")
export INSTALLED
# Shells on MSYS2, and on Cygwin, but for its fish: that kills any other as it starts.
/c/msys64/usr/bin/bash -lc 'pacman -Sy --noconfirm --needed zsh fish' > results/msys2.txt 2>&1
curl -fsSLo installed/cygwin-setup.exe https://cygwin.com/setup-x86_64.exe &&
	installed/cygwin-setup.exe --quiet-mode --no-shortcuts --no-desktop --site https://mirrors.kernel.org/sourceware/cygwin/ \
		--root 'C:\cygwin64' --local-package-dir 'C:\cygwin-packages' --packages zsh > results/cygwin.txt 2>&1
MSYS_SHELLS=$(for dir in /c/msys64/usr/bin /c/cygwin64/bin; do
	for shell in bash zsh fish; do
		[ -e "$dir/$shell.exe" ] && cygpath -w "$dir/$shell.exe"
	done
done)
export MSYS_SHELLS
for try in none mode; do
	TRY=$try go test -count=1 -timeout 4m -v -run 'TestTry$' ./internal/shell > results/try-$try.txt 2>&1
done
grep -h "^TRY" results/try-none.txt | sort | uniq -c | head -50
cp results/try-none.txt results/tests.txt
