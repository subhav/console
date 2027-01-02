#!/bin/sh
# For now: how often two tests fail, before and after, in each console.
cd "$(dirname "$0")/../.."
mkdir -p results conpty
go generate ./internal/conpty || exit
CONPTY_DIR=$(cygpath -w "$PWD/internal/conpty/amd64")
export CONPTY_DIR POSIX_SHELLS='C:\msys64\usr\bin\bash.exe'
git fetch -q --depth 1 origin claude/experiments && git worktree add -q ../base FETCH_HEAD
here=$PWD/results
(cd ../base && go test -c -o "$here/../base.test.exe" ./internal/shell)
go test -c -o new.test.exe ./internal/shell
repeat() { # name, program, count, tests
	(cd internal/shell && "../../$2" -test.v -test.count=$3 -test.run "$4") > "results/$1.txt" 2>&1
	echo "$1: $(grep -ac -- '^ *--- PASS.*' "results/$1.txt") passed, $(grep -a -- '^ *--- FAIL' "results/$1.txt" | sed 's/ (.*//' | sort | uniq -c | tr '\n' ';')" | tee -a results/counts.txt
}
ls -l *.exe internal/conpty/amd64
for which in base new ours; do
	test=$which; [ $which = ours ] && test=new && export CONHOST=1
	repeat $which-line $test.test.exe 15 'TestPosix/.*bash.exe/input'
	repeat $which-interrupt $test.test.exe 10 'TestPosixInterrupt/^bash$'
done
export CONHOST=
export CONHOST_TRACE=1
repeat traced new.test.exe 25 'TestPosix/.*bash.exe/input/A_line'
