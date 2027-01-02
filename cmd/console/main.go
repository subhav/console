// The icon of console.exe, in Explorer and on its window (whose class has
// the program's icon, IDI_APPLICATION): from web/static/console.ico.
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64,arm64

// Command console is the Raggedy Console, a shell in a window. It's two
// programs in one binary, which share no code: the app (see package app),
// which serves the web client and relays each page's connection to a
// server; and the server (see package server), which runs a shell, here or
// on another machine.
//
//	console [flags]         open a window
//	console web [flags]     serve the console to a browser, with no window
//	console server [flags]  start a session, or attach to one (-attach), on stdin and stdout, as for an editor; with -mux, many, for the app
//	console sessions        list the sessions running (with -ssh, on that host); -kill id ends one, -json lists them as JSON
//	console log SESSION     list the commands run in a session on this machine; or with SESSION/COMMAND, print one and its output
//
// Run from the repository root. During development, serve the client straight
// from disk so that editing a file and refreshing the browser is the whole loop:
//
//	go run ./cmd/console web -web_dir=web
//
// Without -web_dir, the client embedded in the binary is served.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"strings"

	"github.com/raggedy/console/cmd/console/app"
	"github.com/raggedy/console/web"
)

var (
	addr       = flag.String("addr", "", "Address to listen on, host:port: by default 127.0.0.1:14501 for web, and a free port for a window")
	phoneAddr  = flag.String("phone_addr", "127.0.0.1:14502", "Address to listen on for phones, host:port, if they're turned on in Settings")
	webDir     = flag.String("web_dir", "", "Serve the client from this directory instead of the embedded copy (for development)")
	startDir   = flag.String("dir", home(), "Directory to start shells in")
	shellCmd   = flag.String("shell", "", "Shell to run: bash, zsh, fish, osh, ysh, pwsh, powershell or sh, or a path to one. The default is $SHELL if it's one of those but sh, and otherwise bash (on a Mac, zsh), or sh without it; on Windows, pwsh, or powershell without it")
	agent      = flag.String("agent", "", "Command that starts a coding agent where shells run, one that speaks the Agent Client Protocol (ACP) on its stdin and stdout. The default is claude-agent-acp")
	sshHost    = flag.String("ssh", "", "Run shells on this host over ssh ([user@]host, or a name from ~/.ssh/config)")
	sshCmd     = flag.String("ssh_console", "", "With -ssh: the console command on the host, if it's not to be copied there")
	attach     = flag.String("attach", "", "Open the window on this session, as console sessions lists it; or, with all, on every one that's detached, each in a tab. If there's none, on a new shell. With server: the session to attach to")
	shortcut   = flag.String("shortcut", "", "Open the window at one of your shortcuts, by its name")
	alone      = flag.Bool("alone", false, "Open the window in a process of its own, even if a console with others is running. So do all flags but -ssh, -dir and -attach")
	private    = flag.Bool("private", false, "With server: start a session that isn't offered to others, and ends soon after its client goes, even if it's lost")
	agentSess  = flag.Bool("agent_session", false, "With server: start a session with a coding agent (-agent), in place of a shell")
	keepOutput = flag.Int("keep_output", 0, "With server: about how much of its commands' output the session keeps, in MB; 0 for the usual, 64")
	keepClosed = flag.Int("keep_closed", 0, "With server: how long the session waits, once closed, to be opened again, in minutes; 0 for the usual, 1")
	mux        = flag.Bool("mux", false, "With server: run many sessions, each on a stream of its own, as the app asks for them")
	kill       = flag.String("kill", "", "With sessions: the session to end")
	asJSON     = flag.Bool("json", false, "With sessions: list them as JSON")
	asApp      = flag.Bool("app", false, "With web: show the console as in the app's window, with its tabs and bars, in the browser's tab (for development)")
	wsl        wslFlag
)

func init() {
	flag.Var(&wsl, "wsl", "Run shells in WSL, from Windows, which is the default there if it's installed; -wsl=name for a distribution other than the default, and -wsl=false for Windows' own shells")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), `Usage:
  console [flags]      open a window: the console, as an app
  console web [flags]  serve it to a browser, at the URL it prints
  console sessions     list the sessions running (with -ssh, on that host); -kill id ends one
  console log SESSION  list what was run in a session on this machine; with /COMMAND after it, print that and its output

Flags:
`)
		flag.PrintDefaults()
	}
}

// wslFlag is -wsl, for the default distribution, -wsl=name, or -wsl=false, for
// Windows itself.
type wslFlag struct {
	set    bool
	no     bool // -wsl=false
	distro string
}

func (w *wslFlag) String() string   { return w.distro }
func (w *wslFlag) IsBoolFlag() bool { return true }

func (w *wslFlag) Set(v string) error {
	*w = wslFlag{set: v != "false", no: v == "false"}
	if w.set && v != "true" {
		w.distro = v
	}
	return nil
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
	of := ""
	if command == "log" && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		of, args = args[0], args[1:]
	}
	flag.CommandLine.Parse(args)
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected %q\n", flag.Arg(0))
		os.Exit(2)
	}
	switch command {
	case "":
		os.Exit(app.Run(appConfig(false)))
	case "web":
		os.Exit(app.Run(appConfig(true)))
	case "server":
		runServer()
	case "log":
		os.Exit(log(of))
	case "sessions":
		if *sshHost != "" || wsl.set || runtime.GOOS == "windows" && !wsl.no {
			// Where sessions run.
			var args []string
			if *kill != "" {
				args = []string{"-kill", *kill}
			}
			if *asJSON {
				args = append(args, "-json")
			}
			os.Exit(app.Sessions(appConfig(false), args))
		}
		os.Exit(listSessions())
	default:
		// Said so that an app newer than this console can tell it is.
		fmt.Fprintf(os.Stderr, "unknown command %q\n", command)
		flag.Usage()
		os.Exit(2)
	}
}

// serverArgs are the flags for shells given, to pass on to servers:
// -dir, -shell and -agent. Those not given are left to the server, whose home
// directory, on another machine, may be another.
func serverArgs() []string {
	var args []string
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "dir" || f.Name == "shell" || f.Name == "agent" {
			args = append(args, "-"+f.Name+"="+f.Value.String())
		}
	})
	return args
}

// standsAlone reports whether a flag is given that holds for a whole app,
// not only for where its first window is.
func standsAlone() bool {
	alone := false
	flag.Visit(func(f *flag.Flag) {
		alone = alone || f.Name != "ssh" && f.Name != "dir" && f.Name != "attach" && f.Name != "shortcut"
	})
	return alone
}

func appConfig(serve bool) app.Config {
	where := *addr
	switch {
	case where != "":
	case serve:
		where = "127.0.0.1:14501"
	default:
		where = "127.0.0.1:0"
	}
	return app.Config{Serve: serve, AppWindow: *asApp, Addr: where, PhoneAddr: *phoneAddr, Alone: standsAlone(), Client: client(), Args: serverArgs(), Attach: *attach, Shortcut: *shortcut, SSH: *sshHost, SSHConsole: *sshCmd, WSL: wsl.set, Windows: wsl.no, Distro: wsl.distro}
}

func home() string {
	dir, _ := os.UserHomeDir()
	return dir
}

// client is the web client's files: those built in, or with -web_dir,
// those on disk.
func client() fs.FS {
	if *webDir != "" {
		return os.DirFS(*webDir)
	}
	return web.FS
}
