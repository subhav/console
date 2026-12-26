package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// What differs between the desktops files are opened on: Linux's and a Mac's.

// opener is the command that opens a path with the desktop's default
// application, as double-clicking it in a file manager would.
var opener = func(path string) *exec.Cmd {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "--", path)
	}
	return exec.Command("xdg-open", path)
}

// runnable are extensions of things that opening would run rather than
// show: app bundles and launchers.
var runnable = map[string]bool{".app": true, ".command": true, ".desktop": true, ".terminal": true, ".tool": true, ".workflow": true}

// isProgram reports whether opening a file, or an app's folder, could run it.
func isProgram(path string, info os.FileInfo) bool {
	if runnable[strings.ToLower(filepath.Ext(path))] {
		return true
	}
	if !info.Mode().IsRegular() {
		return false
	}
	return info.Mode()&0o111 != 0
}

// hasDesktop reports whether a file opened here opens where the user sees
// it, on this machine's desktop. An ssh session's isn't, unless it forwards
// a display, which openFile then opens files on.
func hasDesktop() bool {
	if runtime.GOOS == "darwin" {
		return os.Getenv("SSH_CONNECTION") == ""
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}
