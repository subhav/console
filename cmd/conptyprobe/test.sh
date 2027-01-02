#!/bin/sh
# For now: how often two tests fail, before and after, in each console.
cd "$(dirname "$0")/../.."
mkdir -p results conpty
go generate ./internal/conpty || exit
CONPTY_DIR=$(cygpath -w "$PWD/internal/conpty/amd64")
/c/msys64/usr/bin/bash -lc 'pacman -Sy --noconfirm --needed zsh fish' > results/msys2.txt 2>&1
POSIX_SHELLS=$(for shell in bash zsh fish; do cygpath -w /c/msys64/usr/bin/$shell.exe; done)
export CONPTY_DIR POSIX_SHELLS
git fetch -q --depth 1 origin claude/experiments && git worktree add -q ../base FETCH_HEAD
here=$PWD/results
(cd ../base && go test -c -o "$here/../base.test.exe" ./internal/shell)
go test -c -o new.test.exe ./internal/shell
repeat() { # name, program, count, tests
	(cd internal/shell && "../../$2" -test.v -test.count=$3 -test.run "$4") > "results/$1.txt" 2>&1
	echo "$1: $(grep -ac -- '^ *--- PASS.*' "results/$1.txt") passed, $(grep -a -- '^ *--- FAIL' "results/$1.txt" | sed 's/ (.*//' | sort | uniq -c | tr '\n' ';')" | tee -a results/counts.txt
}
ls -l *.exe internal/conpty/amd64
export CONHOST_TRACE=1
for n in 1 2 3; do
	for which in new base ours; do
		test=$which
		export CONHOST=
		[ $which = ours ] && test=new && export CONHOST=1
		repeat $which-$n $test.test.exe 1 'Posix|TestInterrupt|TestTranscripts'
	done
done
