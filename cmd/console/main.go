// Command console is the Raggedy Console: a server that runs shells for its
// web client, and a launcher that opens that client in a window of its own.
//
// Run from the repository root. During development, serve the client straight
// from disk so that editing a file and refreshing the browser is the whole loop:
//
//	go run ./cmd/console -web_dir=web
//
// Without -web_dir, the client embedded in the binary is served.
//
// With -app, it's the launcher: it starts a server (console -serve) as a
// child, here or with -ssh on another machine, opens a window for it, and
// exits with it. The server says how to reach it, and reports the window's
// place to keep, in lines of JSON on its stdout (see handshake), and exits
// when its stdin closes: so whatever runs a command can run the server.
package main

import (
	"flag"
	"fmt"
	"os"
)

var (
	addr     = flag.String("addr", "127.0.0.1:14501", "Address to listen on: host:port, or unix:/path for a socket. With -serve, a free port unless given")
	webDir   = flag.String("web_dir", "", "Serve the client from this directory instead of the embedded copy (for development)")
	startDir = flag.String("dir", os.Getenv("HOME"), "Directory to start shells in")
	shellCmd = flag.String("shell", "", "Shell to run: bash or fish, or a path to one. The default is $SHELL if it's fish, and bash otherwise")
	serve    = flag.Bool("serve", false, "Run as a launcher's server: say how to reach it on stdout, and exit once no window is open or stdin closes")
	app      = flag.Bool("app", false, "Open a window for the console, as an app: start a server for it (with -ssh, on another machine), and exit with it")
	sshHost  = flag.String("ssh", "", "With -app: run the server on this host over ssh ([user@]host, or a name from ~/.ssh/config), and tunnel to it")
	sshCmd   = flag.String("ssh_console", "", "With -ssh: the console command on the host, if it's not to be copied there (see -app)")
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "pager" {
		// Shells' programs run this binary as their $PAGER.
		os.Exit(pagerMain())
	}
	flag.Parse()
	if *app {
		os.Exit(launch())
	}
	if *sshHost != "" {
		fmt.Fprintln(os.Stderr, "-ssh goes with -app")
		os.Exit(2)
	}
	runServer()
}

// flagSet reports whether the flag was given on the command line.
func flagSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
