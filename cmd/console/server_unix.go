//go:build !windows

package main

import (
	"io/fs"
	"os"

	"github.com/raggedy/console/cmd/console/server"
	"github.com/raggedy/console/internal/pager"
	"github.com/raggedy/console/web"
)

// pagerMain runs the pager, if this program was run as one.
func pagerMain() (int, bool) {
	if !pager.Invoked() {
		return 0, false
	}
	return pager.Main(), true
}

func runServer() {
	var client fs.FS = web.FS
	if *webDir != "" {
		client = os.DirFS(*webDir)
	}
	where := *addr
	if *serve && !flagSet("addr") {
		where = "127.0.0.1:0"
	}
	server.Run(server.Config{Addr: where, Client: client, Dir: *startDir, Shell: *shellCmd, Launched: *serve})
}
