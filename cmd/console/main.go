// Command console runs shells for the Raggedy Console, each session in a process
// of its own (see package server).
//
//	console server [flags]  start a session, or attach to one (-attach), on stdin and stdout, as for an editor; with -mux, many, for the app
//	console sessions        list the sessions running; -kill id ends one, -json lists them as JSON
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

var (
	startDir = flag.String("dir", os.Getenv("HOME"), "Directory to start shells in")
	shellCmd = flag.String("shell", "", "Shell to run: bash, zsh, fish, osh, ysh or sh, or a path to one. The default is $SHELL if it's one of those but sh, and otherwise bash (on a Mac, zsh), or sh without it")
	attach   = flag.String("attach", "", "With server: the session to attach to")
	private  = flag.Bool("private", false, "With server: start a session that isn't offered to others, and ends soon after its client goes, even if it's lost")
	mux      = flag.Bool("mux", false, "With server: run many sessions, each on a stream of its own, as the app asks for them")
	kill     = flag.String("kill", "", "With sessions: the session to end")
	asJSON   = flag.Bool("json", false, "With sessions: list them as JSON")
)

func init() {
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), `Usage:
  console server       start a session, on stdin and stdout
  console sessions     list the sessions running; -kill id ends one

Flags:
`)
		flag.PrintDefaults()
	}
}

func main() {
	if code, ok := helperMain(); ok {
		// Shells' programs run this binary as their $PAGER and $BROWSER,
		// by links.
		os.Exit(code)
	}
	command, args := "", os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	flag.CommandLine.Parse(args)
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected %q\n", flag.Arg(0))
		os.Exit(2)
	}
	switch command {
	case "server":
		runServer()
	case "sessions":
		os.Exit(listSessions())
	default:
		// Said so that an app newer than this console can tell it is.
		fmt.Fprintf(os.Stderr, "unknown command %q\n", command)
		flag.Usage()
		os.Exit(2)
	}
}
