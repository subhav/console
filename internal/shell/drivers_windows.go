package shell

import (
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// Kinds are the shells there's a driver for: PowerShell; Windows PowerShell, 5.1,
// which Windows comes with; and Git's bash.
var Kinds = []string{"pwsh", "powershell", "bash"}

func newDriver(kind string, s *Shell) driver {
	base := baseDriver{s}
	if kind == "bash" {
		return &gitBashDriver{bashDriver{lineDriver{base, ansiCQuote, map[int]word{}}}}
	}
	return &powershellDriver{base}
}

// Find finds a shell by its name or path. The bash on the PATH may be WSL's, which
// runs there, so by that name it's Git's, as its perl is.
func Find(shell string) (string, error) {
	if shell != "bash" && shell != "perl" {
		return exec.LookPath(shell)
	}
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		key, err := registry.OpenKey(root, `Software\GitForWindows`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		dir, _, err := key.GetStringValue("InstallPath")
		key.Close()
		// Not bin\bash.exe, which only starts this.
		path := filepath.Join(dir, "usr", "bin", shell+".exe")
		if _, serr := os.Stat(path); err == nil && serr == nil {
			return path, nil
		}
	}
	return "", &exec.Error{Name: shell, Err: exec.ErrNotFound}
}
