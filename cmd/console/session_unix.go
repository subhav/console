//go:build !windows

package main

import (
	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/internal/pager"
)

// pagerMain runs the pager, if this program was run as one.
func pagerMain() (int, bool) {
	if !pager.Invoked() {
		return 0, false
	}
	return pager.Main(), true
}

func runSession() {
	session.Run(session.Config{Dir: *startDir, Shell: *shellCmd})
}
