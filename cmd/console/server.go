package main

import (
	"os"

	"github.com/raggedy/console/cmd/console/server"
)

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
