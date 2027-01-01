package main

import (
	"os"

	"github.com/raggedy/console/cmd/console/server"
)

func runServer() {
	if *mux {
		server.Mux(server.Config{Dir: *startDir, Shell: *shellCmd})
	}
	server.Run(server.Config{Dir: *startDir, Shell: *shellCmd, Attach: *attach, Private: *private, KeepOutput: *keepOutput, KeepClosed: *keepClosed})
}

func listSessions() int {
	return server.Sessions(*kill, *asJSON, os.Stdout)
}
