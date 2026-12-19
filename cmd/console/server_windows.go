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
