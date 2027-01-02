#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
cd "$(dirname "$0")/../.."
mkdir -p results installed
export GOCACHE="$(go env GOCACHE)" # which is in $LOCALAPPDATA
LOCALAPPDATA=$(cygpath -w "$PWD/installed") ./install.sh || exit
INSTALLED=$(cygpath -w "$PWD/installed/raggedy-console")
export INSTALLED

go test -c -o installed/shell.test.exe ./internal/shell || exit
ssh-keygen -q -t ed25519 -N '' -f installed/key
powershell -NoProfile -ExecutionPolicy Bypass -File cmd/conptyprobe/sshd.ps1 > results/sshd.txt 2>&1
host="$(whoami | sed 's/.*[+\\]//')@127.0.0.1"
over() { ssh -i installed/key -o IdentitiesOnly=yes -o UserKnownHostsFile=installed/known -o StrictHostKeyChecking=accept-new -o ConnectTimeout=20 "$host" "$@"; }
com="$INSTALLED\\console.com"
here=$(cygpath -w "$PWD")
there() { tasklist //fo csv //nh | grep -i 'console.com\|pwsh\|powershell' | cut -c1-80; }
say() { echo; echo "== $*"; }
{
	say who; over 'echo %USERNAME% %SESSIONNAME% %LOCALAPPDATA%'
	over 'powershell -NoProfile -Command "(Get-Process -Id $PID).SessionId; [Environment]::UserInteractive"'
	say local session; powershell -NoProfile -Command '(Get-Process -Id $PID).SessionId'
	say sh line; over 'uname -sm || echo no'
	say before; there
	say a session, its client goes
	(sleep 6; echo '{"type":"run","id":1,"command":"$x = 42; $x"}'; sleep 3) | timeout 30 ssh -i installed/key -o IdentitiesOnly=yes -o UserKnownHostsFile=installed/known "$host" "$com server" | cut -c1-300
	sleep 3
	say after; there
	say listed here; "$INSTALLED/console.com" sessions -wsl=false
	say listed over ssh; over "$com sessions -wsl=false"
	id=$("$INSTALLED/console.com" sessions -wsl=false -json | grep -o '"[a-z]*-[a-z0-9-]*"\|"id":"[^"]*"' | head -1); echo "id $id"
	"$INSTALLED/console.com" sessions -wsl=false -json
	say a session, its connection is lost
	(sleep 60) | ssh -i installed/key -o IdentitiesOnly=yes -o UserKnownHostsFile=installed/known "$host" "$com server" > results/lost.txt & lost=$!
	sleep 9; say with it; there; kill -9 $lost; taskkill //f //im ssh.exe; sleep 5
	say after; there
	"$INSTALLED/console.com" sessions -wsl=false
} > results/ssh.txt 2>&1
timeout 330 ssh -i installed/key -o IdentitiesOnly=yes -o UserKnownHostsFile=installed/known "$host" "cd /d $here\\internal\\shell && set INSTALLED=$INSTALLED&& $here\\installed\\shell.test.exe -test.v -test.timeout 5m" > results/tests.txt 2>&1
