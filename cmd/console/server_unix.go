//go:build !windows

package main

import (
	"os"

	"github.com/raggedy/console/cmd/console/server"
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

func runServer() {
	if *mux {
		server.Mux(server.Config{Dir: *startDir, Shell: *shellCmd, Agent: *agent})
	}
	server.Run(server.Config{Dir: *startDir, Shell: *shellCmd, Agent: *agent, AgentSession: *agentSess, Attach: *attach, Private: *private, KeepOutput: *keepOutput, KeepClosed: *keepClosed})
}

func log(of string) int { return server.Log(of, os.Stdout) }

func listSessions() int {
	return server.Sessions(*kill, *asJSON, os.Stdout)
}
