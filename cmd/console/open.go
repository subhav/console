package main

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// opener is the command that opens a path with the desktop's default
// application, as double-clicking it in a file manager would.
var opener = func(path string) *exec.Cmd {
	switch {
	case runtime.GOOS == "darwin":
		return exec.Command("open", "--", path)
	case isWSL():
		return windowsOpener(path)
	}
	return exec.Command("xdg-open", path)
}

// windowsOpener opens a path with Windows' default application, from WSL,
// given its Windows path (\\wsl.localhost\... for a file in Linux).
// explorer.exe takes the path as it is, where cmd.exe's start would parse
// it, and exits 1 even when it worked.
func windowsOpener(path string) *exec.Cmd {
	return exec.Command("sh", "-c", `explorer.exe "$(wslpath -w "$1")"; exit 0`, "sh", path)
}

// isWSL reports whether this is Linux under Windows (WSL), where the
// desktop, its browsers and its default applications are Windows'.
func isWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	_, err := os.Stat("/proc/sys/fs/binfmt_misc/WSLInterop")
	return err == nil
}

// runnable are extensions of things that opening would run rather than
// show: app bundles and launchers.
var runnable = map[string]bool{".app": true, ".command": true, ".desktop": true, ".terminal": true, ".tool": true, ".workflow": true}

// openFile opens a file:// hyperlink from a program's output (OSC 8). The
// program chose where the link points and the user sees only its text, so
// it opens files and folders on this machine, never programs.
func openFile(uri string) error {
	path, err := localPath(uri)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if runnable[strings.ToLower(filepath.Ext(path))] || info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
		return fmt.Errorf("not opening %s: it's a program", filepath.Base(path))
	}
	cmd := opener(path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Its own session, so ^C to the server doesn't reach the application.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			err = fmt.Errorf("%s", msg)
		}
		return fmt.Errorf("couldn't open %s: %w", filepath.Base(path), err)
	}
	return nil
}

// localPath is the path a file:// URI names, if it's on this machine.
func localPath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || !filepath.IsAbs(u.Path) {
		return "", fmt.Errorf("not a file link: %q", uri)
	}
	if !isThisHost(u.Host) {
		return "", fmt.Errorf("%s is on %s, not this machine", filepath.Base(u.Path), u.Host)
	}
	return filepath.Clean(u.Path), nil
}

func isThisHost(host string) bool {
	if host == "" || host == "localhost" {
		return true
	}
	name, err := os.Hostname()
	return err == nil && strings.EqualFold(host, name)
}
