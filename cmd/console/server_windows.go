package main

import (
	"fmt"
	"os"
)

// The server runs shells in a terminal of their own, which Windows doesn't
// have: on Windows, this is only the launcher, for a server elsewhere.

func pagerMain() int { return 2 }

func runServer() {
	fmt.Fprintln(os.Stderr, "The console's server runs on Linux and macOS. On Windows, open one on another machine with: console -app -ssh host")
	os.Exit(2)
}
