package server

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// Each session has a socket, which clients attach to, and a log, in
// %LOCALAPPDATA%\raggedy-console\sessions, which only the user may open.

// socketDir is the folder of sessions' sockets, made if need be.
func socketDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "raggedy-console", "sessions")
	return dir, os.MkdirAll(dir, 0o700)
}

// readyEnv has the handle of readyFile, in the session's process.
const readyEnv = "RAGGEDY_CONSOLE_READY"

// detach has cmd run in a console of its own, with no window, and so outlive this
// process. It gets ready, as readyFile.
func detach(cmd *exec.Cmd, ready *os.File) {
	handle := syscall.Handle(ready.Fd())
	windows.SetHandleInformation(windows.Handle(handle), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)
	cmd.Env = append(cmd.Env, readyEnv+"="+strconv.FormatUint(uint64(handle), 10))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW, AdditionalInheritedHandles: []syscall.Handle{handle}}
}

func readyFile() *os.File {
	handle, _ := strconv.ParseUint(os.Getenv(readyEnv), 10, 64)
	os.Unsetenv(readyEnv)
	windows.SetHandleInformation(windows.Handle(handle), windows.HANDLE_FLAG_INHERIT, 0)
	return os.NewFile(uintptr(handle), "ready")
}

// defaultShell is PowerShell, or if it isn't installed, Windows' own, which is 5.1,
// and never to be newer.
func defaultShell() string {
	if _, err := exec.LookPath("pwsh"); err == nil {
		return "pwsh"
	}
	return "powershell"
}

// sweep removes what ended sessions left: their logs, and links to this program,
// which Windows keeps while they're in use, as a running session's are.
func sweep(dir string) {
	logs, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	for _, log := range logs {
		if _, err := os.Lstat(strings.TrimSuffix(log, ".log") + ".sock"); os.IsNotExist(err) {
			os.Remove(log)
		}
	}
}

// taken reports whether that's why a port can't be listened on. One that Windows
// reserves can't be tried.
func taken(err error) bool {
	return errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)
}
