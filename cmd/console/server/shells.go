package server

import (
	"bufio"
	"cmp"
	"os"
	"os/exec"

	"github.com/raggedy/console/internal/shell"
)

// installedShells are the shells here that sessions can run: one of each kind, by
// name if it's on $PATH, or else by its path in etcShells, the system's list
// (/etc/shells). And which of them is of the kind of one, or that one, if none is.
func installedShells(one, etcShells string) (shells []string, same string) {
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
	shells = []string{}
	for _, kind := range shell.Kinds {
		found := paths[kind]
		if _, err := exec.LookPath(kind); err == nil {
			found = kind
		}
		if found == "" {
			continue
		}
		shells = append(shells, found)
		if kind == shell.Kind(one) {
			same = found
		}
	}
	return shells, cmp.Or(same, one)
}
