package process

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"

	"golang.org/x/sys/unix"
)

// Name returns a process's command name, or "" if it's gone.
func Name(pid int) string {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return ""
	}
	return unix.ByteSliceToString(p.Proc.P_comm[:])
}

// InSession lists the processes in session sid.
func InSession(sid int) []int {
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

// Env is a process's environment, if it may be read: the system's own
// programs' may not.
func Env(pid int) ([]string, error) {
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
