package server

import (
	"bufio"
	"os"
	"os/exec"

	"github.com/raggedy/console/internal/shell"
)

// otherShells are the shells here that sessions can run besides usual, the
// one they do: one of each kind, by name if it's on $PATH, or else by its path
// in etcShells, the system's list (/etc/shells).
func otherShells(usual, etcShells string) []string {
	paths := map[string]string{}
	if f, err := os.Open(etcShells); err == nil {
		defer f.Close()
		for line := bufio.NewScanner(f); line.Scan(); {
			path := line.Text()
			kind := shell.Kind(path)
			if _, err := exec.LookPath(path); kind != "" && paths[kind] == "" && err == nil {
				paths[kind] = path
			}
		}
	}
	others := []string{}
	for _, kind := range shell.Kinds {
		if kind == shell.Kind(usual) {
			continue
		}
		if _, err := exec.LookPath(kind); err == nil {
			others = append(others, kind)
		} else if paths[kind] != "" {
			others = append(others, paths[kind])
		}
	}
	return others
}
