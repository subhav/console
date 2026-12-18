package main

import (
	"fmt"
	"os"
)

// A session runs shells in a terminal of their own, which Windows doesn't
// have: on Windows, the console is only the app, for sessions elsewhere.

func pagerMain() (int, bool) { return 0, false }

func runSession() {
	fmt.Fprintln(os.Stderr, "Sessions run on Linux and macOS: on Windows, the console runs them in WSL, or over ssh")
	os.Exit(2)
}
