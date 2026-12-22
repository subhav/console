package shell

import "golang.org/x/sys/unix"

// processName returns a process's command name, or "" if it's gone.
func processName(pid int) string {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return ""
	}
	return unix.ByteSliceToString(p.Proc.P_comm[:])
}

// sessionPIDs lists the processes in session sid.
func sessionPIDs(sid int) []int {
	all, _ := unix.SysctlKinfoProcSlice("kern.proc.all")
	var pids []int
	for _, p := range all {
		pid := int(p.Proc.P_pid)
		if s, err := unix.Getsid(pid); err == nil && s == sid {
			pids = append(pids, pid)
		}
	}
	return pids
}

// interruptForeground sends SIGINT to the foreground job of the terminal
// whose pty master is fd. The terminal's own way loses output not yet read,
// so it's only for a job that's another user's (sudo's), which it reaches.
func interruptForeground(fd int) error {
	pgid, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil || pgid <= 0 { // no job: 0 would be our own group
		return err
	}
	if err := unix.Kill(-pgid, unix.SIGINT); err != unix.EPERM {
		return err
	}
	return unix.IoctlSetInt(fd, unix.TIOCSIG, int(unix.SIGINT))
}
