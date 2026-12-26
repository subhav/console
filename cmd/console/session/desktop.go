package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// What differs between the desktops files are opened on: Linux's, a Mac's, and
// in WSL, Windows'.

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
// explorer.exe takes the path as it is, where cmd.exe's start would parse it,
// and exits 1 even when it worked.
func windowsOpener(path string) *exec.Cmd {
	return exec.Command("sh", "-c", `explorer.exe "$(wslpath -w "$1")"; exit 0`, "sh", path)
}

// runnable are extensions of things that opening would run rather than
// show: app bundles and launchers.
var runnable = map[string]bool{".app": true, ".command": true, ".desktop": true, ".terminal": true, ".tool": true, ".workflow": true}

// windowsPrograms are extensions of files Windows runs, or that say what to
// run, when opened; and windowsScripts, of those that are text.
var (
	windowsPrograms = strings.Fields(".appref-ms .application .chm .com .cpl .exe .gadget .hlp .jar .lnk .msc .msi .msix .msp .mst .pif .scf .scr .settingcontent-ms .url .xll")
	windowsScripts  = strings.Fields(".bat .cmd .hta .inf .js .jse .ps1 .psm1 .py .pyw .reg .rb .pl .sct .sh .vb .vbe .vbs .ws .wsc .wsf .wsh")
)

// windowsExt is a path's extension as Windows sees it, which ignores dots
// and spaces at the end.
func windowsExt(path string) string {
	return strings.ToLower(filepath.Ext(strings.TrimRight(path, ". ")))
}

// isProgram reports whether opening a file, or an app's folder, could run it.
func isProgram(path string, info os.FileInfo) bool {
	if runnable[strings.ToLower(filepath.Ext(path))] {
		return true
	}
	if !info.Mode().IsRegular() {
		return false
	}
	if ext := windowsExt(path); isWSL() && (slices.Contains(windowsPrograms, ext) || slices.Contains(windowsScripts, ext)) {
		return true
	}
	return info.Mode()&0o111 != 0
}

// scripts are the extensions of text files that opening here could run, for
// a click to open them as text.
func scripts() []string {
	if isWSL() {
		return windowsScripts
	}
	return nil
}

// hasDesktop reports whether a file opened here opens where the user sees
// it, on this machine's desktop. An ssh session's isn't, unless it forwards
// a display, which openFile then opens files on.
func hasDesktop() bool {
	switch {
	case isWSL():
		return true // Windows'
	case runtime.GOOS == "darwin":
		return os.Getenv("SSH_CONNECTION") == ""
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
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
