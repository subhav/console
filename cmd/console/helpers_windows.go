package main

import (
	"os"

	"github.com/raggedy/console/internal/browse"
	"github.com/raggedy/console/internal/pager"
	"github.com/raggedy/console/internal/shell"
)

// helperMain runs the pager, the browser or the keeper of a shell's console, if
// this program was run as one.
func helperMain() (int, bool) {
	switch {
	case pager.Invoked():
		return pager.Main(), true
	case browse.Invoked():
		return browse.Main(os.Args), true
	case shell.KeeperInvoked():
		return shell.KeeperMain(), true
	}
	return 0, false
}
