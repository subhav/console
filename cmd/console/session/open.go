package session

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"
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
// given its Windows path (\\wsl.localhost\... for a file in Linux): a
// script in Notepad, as its default application would run it. explorer.exe
// takes the path as it is, where cmd.exe's start would parse it, and exits 1
// even when it worked.
func windowsOpener(path string) *exec.Cmd {
	program := "explorer.exe"
	if info, err := os.Stat(path); err == nil && isWindowsScript(path, info) {
		program = "notepad.exe"
	}
	return exec.Command("sh", "-c", `"$2" "$(wslpath -w "$1")"; exit 0`, "sh", path, program)
}

// runnable are extensions of things that opening would run rather than
// show: app bundles and launchers.
var runnable = map[string]bool{".app": true, ".command": true, ".desktop": true, ".terminal": true, ".tool": true, ".workflow": true}

// windowsPrograms are extensions of files Windows runs, or that say what to
// run, when opened; and windowsScripts, of those that are text.
var (
	windowsPrograms = extensions("appref-ms application chm com cpl exe gadget hlp jar lnk msc msi msix msp mst pif scf scr settingcontent-ms url xll")
	windowsScripts  = extensions("bat cmd hta inf js jse ps1 psm1 py pyw reg rb pl sct sh vb vbe vbs ws wsc wsf wsh")
)

func extensions(names string) map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Fields(names) {
		set["."+name] = true
	}
	return set
}

// windowsExt is a path's extension as Windows sees it, which ignores dots
// and spaces at the end.
func windowsExt(path string) string {
	return strings.ToLower(filepath.Ext(strings.TrimRight(path, ". ")))
}

// isWindowsScript reports whether Windows would run a file, which is text.
func isWindowsScript(path string, info os.FileInfo) bool {
	return info.Mode().IsRegular() && windowsScripts[windowsExt(path)]
}

// isProgram reports whether opening a file, or an app's folder, would run it.
func isProgram(path string, info os.FileInfo) bool {
	if runnable[strings.ToLower(filepath.Ext(path))] {
		return true
	}
	if !info.Mode().IsRegular() {
		return false
	}
	if isWSL() {
		if isWindowsScript(path, info) {
			return false // opens as text
		}
		if windowsPrograms[windowsExt(path)] {
			return true
		}
	}
	return info.Mode()&0o111 != 0
}

// openFile opens a file:// link from a program's output: one it made
// (OSC 8), or a location such as main.go:12:5 found in it, whose fragment
// is the line and column ("#12:5"). It opens as a file manager would open it,
// or in the user's editor. The program chose where the link points and the
// user may see only its text, so it opens files and folders on this machine,
// never programs, but to edit. On WSL, a script that Windows would run opens
// as text: in the editor, if there's one.
func openFile(uri string, edit bool) error {
	path, info, err := linkedFile(uri)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	if edit || isWSL() && isWindowsScript(path, info) {
		if e := findEditor(); e != nil {
			line, col := lineOf(uri)
			cmd = e.open(path, line, col)
		} else if edit {
			return fmt.Errorf("couldn't open %s: there's no editor for it", filepath.Base(path))
		}
	}
	if cmd == nil {
		// What a symbolic link names, whose own name may not say what it is.
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
		if isProgram(path, info) {
			return fmt.Errorf("not opening %s: it's a program", filepath.Base(path))
		}
		cmd = opener(path)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Its own session, so ^C to the session doesn't reach the application.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			err = fmt.Errorf("%s", msg)
		}
		return fmt.Errorf("couldn't open %s: %w", filepath.Base(path), err)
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

// maxShown bounds the files readFile reads.
const maxShown = 4 << 20

// readFile is the text of the file a file:// link names, for the client to
// show where it can't be opened (see hasDesktop): a text file, not too big.
func readFile(uri string) (string, error) {
	path, info, err := linkedFile(uri)
	switch {
	case err != nil:
		return "", err
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("can't show %s: it isn't a file", filepath.Base(path))
	case info.Size() > maxShown:
		return "", fmt.Errorf("can't show %s: it's too big", filepath.Base(path))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", fmt.Errorf("can't show %s: it isn't text", filepath.Base(path))
	}
	return string(b), nil
}

// linkedFile is the file a file:// link names, if it's on this machine and
// there.
func linkedFile(uri string) (string, os.FileInfo, error) {
	path, err := localPath(uri)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", nil, fmt.Errorf("there's no %s", path)
	}
	return path, info, err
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

// lineOf is the line and column a link's fragment names, 0 for none.
func lineOf(uri string) (line, col int) {
	u, err := url.Parse(uri)
	if err != nil {
		return 0, 0
	}
	l, c, _ := strings.Cut(u.Fragment, ":")
	line, err = strconv.Atoi(l)
	if err != nil || line < 1 {
		return 0, 0
	}
	if c != "" {
		if col, err = strconv.Atoi(c); err != nil || col < 1 {
			col = 0
		}
	}
	return line, col
}

// An editor opens a file in a window of its own, at a line.
type editor struct {
	name    string
	command []string
	// at are the arguments for a file at a line and column, 0 for none.
	at func(path string, line, col int) []string
}

func (e *editor) open(path string, line, col int) *exec.Cmd {
	return exec.Command(e.command[0], append(e.command[1:], e.at(path, line, col)...)...)
}

// editors are those known to go to a line, by their commands.
var editors = map[string]editor{
	"code":              {name: "VS Code", at: gotoPosition},
	"code-insiders":     {name: "VS Code Insiders", at: gotoPosition},
	"codium":            {name: "VSCodium", at: gotoPosition},
	"cursor":            {name: "Cursor", at: gotoPosition},
	"windsurf":          {name: "Windsurf", at: gotoPosition},
	"subl":              {name: "Sublime Text", at: position},
	"zed":               {name: "Zed", at: position},
	"gedit":             {name: "gedit", at: plusLine},
	"gnome-text-editor": {name: "Text Editor", at: plusLine},
	"kate":              {name: "Kate", at: lineOption},
}

func position(path string, line, col int) []string { return []string{positioned(path, line, col)} }

func gotoPosition(path string, line, col int) []string {
	return []string{"--goto", positioned(path, line, col)}
}

func plusLine(path string, line, _ int) []string {
	if line == 0 {
		return []string{path}
	}
	return []string{"+" + strconv.Itoa(line), path}
}

func lineOption(path string, line, _ int) []string {
	if line == 0 {
		return []string{path}
	}
	return []string{"--line", strconv.Itoa(line), path}
}

// findEditor is the user's editor: $VISUAL's or $EDITOR's, if it's one of
// editors, or else VS Code if it's installed. A terminal's editor, such as
// vim, would need a terminal of its own. Nil if there's none.
func findEditor() *editor {
	for _, command := range []string{os.Getenv("VISUAL"), os.Getenv("EDITOR"), "code"} {
		args := strings.Fields(command)
		if len(args) == 0 {
			continue
		}
		e, ok := editors[strings.TrimSuffix(filepath.Base(args[0]), ".exe")]
		if !ok {
			continue
		}
		if bin, err := lookPath(args[0]); err == nil {
			args[0] = bin
			e.command = args
			return &e
		}
	}
	return nil
}

// editorName is what the user's editor is called, or "" if there's none, or
// it's not on their desktop. It's looked for once, as on WSL the PATH has
// Windows' folders, which are slow to look in.
var editorName = sync.OnceValue(func() string {
	if !hasDesktop() {
		return ""
	}
	if e := findEditor(); e != nil {
		return e.name
	}
	return ""
})

// positioned is a place in a file as editors have it: main.go:12:5, without
// what's 0.
func positioned(path string, line, col int) string {
	for _, n := range []int{line, col} {
		if n > 0 {
			path += ":" + strconv.Itoa(n)
		}
	}
	return path
}

// lookPath finds a program, as exec.LookPath does; tests replace it.
var lookPath = exec.LookPath

// isWSL reports whether this is Linux under Windows (WSL), where the
// desktop, its browsers and its default applications are Windows'.
func isWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	_, err := os.Stat("/proc/sys/fs/binfmt_misc/WSLInterop")
	return err == nil
}
