package main

import (
	"os"

	"github.com/raggedy/console/internal/browse"
	"github.com/raggedy/console/internal/conpty"
	"github.com/raggedy/console/internal/pager"
)

// helperMain runs the pager, the browser or the keeper of a shell's console, if
// this program was run as one.
func helperMain() (int, bool) {
	switch {
	case pager.Invoked():
		return pager.Main(), true
	case browse.Invoked():
		return browse.Main(os.Args), true
	case conpty.KeeperInvoked():
		return conpty.KeeperMain(), true
	}
	return 0, false
}
