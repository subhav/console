package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func openDefault(path string) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}

func apart(*exec.Cmd) {}

// editorProgram is the program to run for an editor's command. VS Code's is a batch
// file, in which cmd.exe would read a file's name again, as part of a command: its
// program is in the folder above.
func editorProgram(path string) (string, bool) {
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		return path, true
	}
	programs, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "..", "*.exe"))
	for _, p := range programs {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && !strings.HasPrefix(strings.ToLower(filepath.Base(p)), "unins") {
			return p, true
		}
	}
	return "", false
}
