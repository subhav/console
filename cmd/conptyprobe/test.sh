#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
cd "$(dirname "$0")/../.."
mkdir -p results conpty
export GOCACHE="$(go env GOCACHE)" # which is in $LOCALAPPDATA
LOCALAPPDATA=$(cygpath -w "$PWD/conpty") ./install.sh || exit
CONPTY_DIR=$(cygpath -w "$PWD/conpty/raggedy-console")
export CONPTY_DIR
# Shells on MSYS2, and on Cygwin, but for its fish: that kills any other as it starts.
/c/msys64/usr/bin/bash -lc 'pacman -Sy --noconfirm --needed zsh fish' > results/msys2.txt 2>&1
curl -fsSLo conpty/cygwin-setup.exe https://cygwin.com/setup-x86_64.exe &&
	conpty/cygwin-setup.exe --quiet-mode --no-shortcuts --no-desktop --site https://mirrors.kernel.org/sourceware/cygwin/ \
		--root 'C:\cygwin64' --local-package-dir 'C:\cygwin-packages' --packages zsh > results/cygwin.txt 2>&1
POSIX_SHELLS=$(for dir in /c/msys64/usr/bin /c/cygwin64/bin; do
	for shell in bash zsh fish; do
		[ -e "$dir/$shell.exe" ] && cygpath -w "$dir/$shell.exe"
	done
done)
export POSIX_SHELLS
go vet ./... || exit
go test -v ./internal/conpty ./internal/conhost ./internal/wincon ./internal/pager ./internal/lines ./internal/vt ./internal/conformance > results/tests.txt 2>&1
status=$?
# In each console: ConPTY's, and ours.
for conhost in "" 1; do
	export CONHOST=$conhost
	out=results/tests${conhost:+-conhost}.txt
	go test -count=1 -timeout 5m -v ./internal/shell ./cmd/console ./cmd/console/host >> $out 2>&1 || status=1
	# The rest of the server's tests are for Unix's shells, and the app's for its programs.
	go test -count=1 -v -run TestAgent ./cmd/console/server >> $out 2>&1 || status=1
done
export CONHOST=
go run ./cmd/conhostprobe > results/speed.txt 2>&1
CONHOST=1 CONHOST_TRACE=1 go test -count=1 -v ./internal/shell -run 'TestPosix/.*msys64.*(bash|fish).exe/(input|shells)/(A_line|The_shell_exits|The_end_of|What)' > results/trace.txt 2>&1
powershell -NoProfile -ExecutionPolicy Bypass -File cmd/conptyprobe/window.ps1 "$CONPTY_DIR\\console.exe" "$(cygpath -w "$PWD/results")" > results/window.txt 2>&1
grep -E '^ *(--- FAIL|ok|FAIL|panic)' results/tests*.txt
printf "%s\n" "$POSIX_SHELLS" > results/shells.txt
exit $status
