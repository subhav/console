package main

import (
	"fmt"
	"os"
)

// A server runs shells in a terminal of their own, which Windows doesn't
// have: on Windows, the console is only the app, for sessions elsewhere.

func helperMain() (int, bool) { return 0, false }

func runServer() {
	fmt.Fprintln(os.Stderr, "The server runs on Linux and macOS: on Windows, the console runs them in WSL, or over ssh")
	os.Exit(2)
}

func log(string) int {
	fmt.Fprintln(os.Stderr, "Sessions run on Linux and macOS: read their logs there")
	return 2
}

func listSessions() int {
	fmt.Fprintln(os.Stderr, "Sessions run on Linux and macOS: list them there")
	return 2
}
