package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"syscall"
)

// Each session has a socket, which clients attach to, and a log, in a
// folder of the user's on this machine's own disk (not a home folder that
// other machines share): $XDG_RUNTIME_DIR/raggedy-console, or else
// raggedy-console-<uid> in the temporary folder.

// socketDir is the folder of sessions' sockets, made if need be.
func socketDir() (string, error) {
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("raggedy-console-%d", os.Getuid()))
	if d := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(d) {
		dir = filepath.Join(d, "raggedy-console")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Only the user may reach their sessions: in a temporary folder that
	// others share, the folder must be theirs alone, not another's ahead of
	// them.
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(st.Uid) != os.Getuid() || info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s isn't a folder of this user's alone", dir)
	}
	return dir, nil
}

func socketPath(dir, id string) string { return filepath.Join(dir, id+".sock") }
func logPath(dir, id string) string    { return filepath.Join(dir, id+".log") }

// newID is a new session's ID.
func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var validID = regexp.MustCompile(`^[0-9a-f]{1,32}$`)

// dial connects to session id's socket.
func dial(id string) (net.Conn, error) {
	if !validID.MatchString(id) {
		return nil, fmt.Errorf("no session %q", id)
	}
	dir, err := socketDir()
	if err != nil {
		return nil, err
	}
	return net.Dial("unix", socketPath(dir, id))
}

// detach starts cmd in a session of its own, with no terminal: so it
// outlives this process, and the ssh connection it may have come by.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
