//go:build !windows

package main

import (
	"github.com/raggedy/console/cmd/console/server"
	"github.com/raggedy/console/internal/pager"
)

// pagerMain runs the pager, if this program was run as one.
func pagerMain() (int, bool) {
	if !pager.Invoked() {
		return 0, false
	}
	return pager.Main(), true
}

func runServer() {
	server.Run(server.Config{Dir: *startDir, Shell: *shellCmd})
}
