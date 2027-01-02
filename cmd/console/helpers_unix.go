//go:build unix

package main

import (
	"os"

	"github.com/raggedy/console/internal/browse"
	"github.com/raggedy/console/internal/pager"
)

// helperMain runs the pager or the browser, if this program was run as one.
func helperMain() (int, bool) {
	switch {
	case pager.Invoked():
		return pager.Main(), true
	case browse.Invoked():
		return browse.Main(os.Args), true
	}
	return 0, false
}
