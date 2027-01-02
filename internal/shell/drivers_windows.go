package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/raggedy/console/internal/terminal/msys"
)

// Kinds are the shells there's a driver for: PowerShell; Windows PowerShell, 5.1,
// which Windows comes with; and MSYS2's, Git's and Cygwin's.
var Kinds = []string{"pwsh", "powershell", "bash", "zsh", "fish"}

func newDriver(kind string, s *Shell) driver {
	base := baseDriver{s}
	lines := lineDriver{base, ansiCQuote, map[int]word{}}
	switch kind {
	case "bash":
		return &bashDriver{lines}
	case "zsh":
		return &zshDriver{lines}
	case "fish":
		return &fishDriver{baseDriver: base}
	}
	return &powershellDriver{base}
}

// Find finds a shell by its name or path. By name, one of MSYS2's isn't the one on the
// PATH, which for bash may be WSL's.
func Find(shell string) (string, error) {
	if !slices.Contains([]string{"bash", "zsh", "fish"}, shell) {
		return exec.LookPath(shell)
	}
	for _, folder := range msys.Folders() {
		path := filepath.Join(folder, shell+".exe")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", &exec.Error{Name: shell, Err: exec.ErrNotFound}
}
