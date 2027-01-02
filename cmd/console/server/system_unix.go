//go:build unix

package server

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"

	"github.com/raggedy/console/internal/shell"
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

// detach has cmd run with no terminal, and so outlive this process, and the ssh
// connection it may have come by. It gets ready, as readyFile.
func detach(cmd *exec.Cmd, ready *os.File) {
	cmd.ExtraFiles = []*os.File{ready}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func readyFile() *os.File {
	syscall.CloseOnExec(3) // what it runs isn't to hold on to it, as whoever started this reads it to its end
	return os.NewFile(3, "ready")
}

// inUsersShell runs a line of shell, in the user's login shell, which has the $PATH
// that their startup files set: over ssh, this process hasn't.
func inUsersShell(line string) *exec.Cmd {
	cmd := exec.Command(cmp.Or(os.Getenv("SHELL"), "sh"), "-l", "-c", line)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // to end with all it runs
	return cmd
}

// notFound is whether that's why one of those failed: 127 is a shell's status for it,
// or env's, for what runs a script.
func notFound(err *exec.ExitError, _ string) bool { return err.ExitCode() == 127 }

// killAll ends one of those, with all it runs.
func killAll(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

// defaultShell is the user's shell if sessions can run it, and bash
// otherwise, or on a system without it, sh. Not sh if that's the user's shell
// and there's bash: it does more. On a Mac it's zsh in place of bash, whose own
// is 3.2: too old, and never to be newer.
func defaultShell() string {
	mac := runtime.GOOS == "darwin"
	if sh := os.Getenv("SHELL"); slices.Contains(shell.Kinds, shell.Kind(sh)) && !(mac && sh == "/bin/bash") {
		return sh
	}
	if mac {
		return "zsh"
	}
	if _, err := exec.LookPath("bash"); err != nil {
		return "sh"
	}
	return "bash"
}

func sweep(string) {} // what a session leaves, which on Windows it can't remove

// taken reports whether that's why a port can't be listened on. One that's only
// root's to have can't be tried.
func taken(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.EACCES)
}
