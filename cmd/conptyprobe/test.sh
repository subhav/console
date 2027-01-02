#!/bin/sh
# What's tried on GitHub's Windows (.github/workflows/windows.yml). It leaves what it
# found in results, here.
cd "$(dirname "$0")/../.."
mkdir -p results installed
export GOCACHE="$(go env GOCACHE)" # which is in $LOCALAPPDATA
LOCALAPPDATA=$(cygpath -w "$PWD/installed") ./install.sh || exit
INSTALLED=$(cygpath -w "$PWD/installed/raggedy-console")
export INSTALLED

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
	say which system; over 'echo $env:OS %OS%'
	serve() { ssh -i installed/key -o IdentitiesOnly=yes -o UserKnownHostsFile=installed/known "$host" "$com server $*" | cut -c1-200; }
	say a session, closed
	(sleep 6; echo '{"type":"run","id":1,"command":"$x = 42; $x"}'; sleep 3) | serve
	sleep 5; say after; there; over "$com sessions -wsl=false"
	id=$("$INSTALLED/console.com" sessions -wsl=false | sed -n 2p | cut -d' ' -f1)
	say "attached again: $id"
	(sleep 3; echo '{"type":"run","id":2,"command":"$x + 1"}'; sleep 2; echo '{"type":"run","id":3,"command":"Start-Sleep 20"}'; sleep 2; echo '{"type":"interrupt","id":3}'; sleep 2; echo '{"type":"run","id":4,"command":"exit 3"}'; sleep 2) | serve "-attach $id"
	sleep 2; say after it exits; there
	say a session, its connection lost
	(sleep 30) | over "$com server" > results/lost.txt & sleep 9
	powershell -NoProfile -Command 'Get-Process sshd | Where-Object { $_.Id -ne (Get-CimInstance Win32_Service | Where-Object Name -eq sshd).ProcessId } | Stop-Process -Force'
	sleep 5; say after; there; "$INSTALLED/console.com" sessions -wsl=false
} > results/ssh.txt 2>&1
cp results/ssh.txt results/tests.txt
