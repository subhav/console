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
	pings() { powershell -NoProfile -Command 'Get-CimInstance Win32_Process -Filter "Name=\"PING.EXE\"" | % { "$($_.ProcessId) parent $($_.ParentProcessId) session $($_.SessionId) user $((Invoke-CimMethod $_ GetOwner).User) $($_.CommandLine)" }'; }
	say here; powershell -NoProfile -ExecutionPolicy Bypass -File cmd/conptyprobe/outlive.ps1; taskkill //f //im ping.exe
	say over ssh; over "powershell -NoProfile -ExecutionPolicy Bypass -File $here\\cmd\\conptyprobe\\outlive.ps1"
	say at once; pings
	sleep 5; say later; pings
} > results/ssh.txt 2>&1
cp results/ssh.txt results/tests.txt
