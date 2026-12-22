package shell

import (
	"syscall"
)

// hangup sends SIGHUP to every process in the session bash leads, as a
// terminal closing would. Bash passes a hangup on to its jobs only some of
// the time (not while it runs a command from server.bash's loop), and not
// at all if it's killed, so this doesn't leave it to bash. Programs that
// mean to outlive the terminal still can: nohup ignores SIGHUP, and setsid
// leaves the session. Stopped jobs get SIGCONT too, to act on it.
func hangup(sid int) {
	for _, pid := range sessionPIDs(sid) {
		syscall.Kill(pid, syscall.SIGHUP)
		syscall.Kill(pid, syscall.SIGCONT)
	}
}
