package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

// sessionPIDs lists the processes in session sid: from /proc on Linux, or
// else from pgrep -s, which macOS and the BSDs have too.
func sessionPIDs(sid int) []int {
	if pids, err := procSessionPIDs(sid); err == nil {
		return pids
	}
	out, _ := exec.Command("pgrep", "-s", strconv.Itoa(sid)).Output()
	var pids []int
	for _, f := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(f); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}

func procSessionPIDs(sid int) ([]int, error) {
	stats, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil || len(stats) == 0 {
		return nil, os.ErrNotExist
	}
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
	return pids, nil
}
