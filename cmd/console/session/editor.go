package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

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
