package shell

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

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

// signalForeground sends sig to the foreground job of the terminal
// whose pty master is fd. The terminal's own way loses output not yet read,
// so it's only for a job that's another user's (sudo's), which it reaches.
func signalForeground(fd int, sig unix.Signal) error {
	pgid, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil || pgid <= 0 { // no job: 0 would be our own group
		return err
	}
	if err := unix.Kill(-pgid, sig); err != unix.EPERM {
		return err
	}
	return unix.IoctlSetInt(fd, unix.TIOCSIG, int(sig))
}

// beingRead guesses whether a program is waiting to read the terminal, in
// canonical mode, which macOS doesn't say: it is if it's been quiet a while.
func (s *Session) beingRead() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.editor.outputAt) >= 200*time.Millisecond
}

// processEnv is a process's environment, if it may be read: the system's own
// programs' may not.
func processEnv(pid int) ([]string, error) {
	// How many arguments it has, its path, those, and its environment.
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, err
	}
	if len(b) < 4 {
		return nil, errors.ErrUnsupported
	}
	args := int(binary.NativeEndian.Uint32(b))
	_, b, _ = bytes.Cut(b[4:], []byte{0})
	all := strings.Split(string(bytes.TrimLeft(b, "\x00")), "\x00")
	if len(all) <= args || all[args] == "" {
		return nil, errors.ErrUnsupported
	}
	return all[args:], nil
}

// pipePaths are paths by which cmd, a shell, can open its pipes: as fds 3 for
// responses and 4 for requests. What the shell runs inherits them, but for what
// it closes them for.
func (s *Session) pipePaths(cmd *exec.Cmd, l launch) (requests, responses string, err error) {
	cmd.ExtraFiles = []*os.File{l.responses, l.requests}
	return "/dev/fd/4", "/dev/fd/3", nil
}
