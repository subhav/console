package shell

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// processName returns a process's command name, or "" if it's gone.
func processName(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// sessionPIDs lists the processes in session sid.
func sessionPIDs(sid int) []int {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	var pids []int
	for _, path := range stats {
		b, err := os.ReadFile(path)
		if err != nil {
			continue // it exited
		}
		// pid (comm) state ppid pgrp session ...; comm may hold anything,
		// so fields count from the last ')'.
		s := string(b)
		fields := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
		if len(fields) < 4 || fields[3] != strconv.Itoa(sid) {
			continue
		}
		if pid, err := strconv.Atoi(strings.Fields(s)[0]); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

// signalForeground sends sig to the foreground job of the terminal
// whose pty master is fd.
func signalForeground(fd int, sig unix.Signal) error {
	return unix.IoctlSetInt(fd, unix.TIOCSIG, int(sig))
}

// beingRead reports whether a program is waiting to read the terminal, in
// canonical mode. A reader waits holding the terminal's read lock, and a read
// that won't wait, as this one, is refused with EAGAIN if it can't have that;
// otherwise, for no bytes, it gets none, and takes nothing from anyone.
//
// Unlike looking the program up in /proc, it works for anyone's program
// (sudo's, su's). It misses those that wait in poll or select before they
// read (read -t, expect), as far as anyone can tell without looking into them.
func (s *Shell) beingRead() bool {
	fd, err := unix.Open(s.ttyName, unix.O_RDONLY|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	_, err = unix.Read(fd, nil)
	return err == unix.EAGAIN
}

// processEnv is a process's environment, if it may be read.
func processEnv(pid int) ([]string, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	return strings.Split(string(b), "\x00"), err
}
