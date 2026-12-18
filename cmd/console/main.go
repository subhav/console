// The icon of console.exe, in Explorer and on its window (whose class has
// the program's icon, IDI_APPLICATION): from web/static/console.ico.
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64,arm64

// Command console is the Raggedy Console: a server that runs shells for its
// web client (see package server), and a launcher that opens that client in
// a window of its own, for a server here or on another machine (see package
// launch).
//
// Run from the repository root. During development, serve the client straight
// from disk so that editing a file and refreshing the browser is the whole loop:
//
//	go run ./cmd/console -web_dir=web
//
// Without -web_dir, the client embedded in the binary is served.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/raggedy/console/cmd/console/launch"
)

var (
	addr     = flag.String("addr", "127.0.0.1:14501", "Address to listen on: host:port, or unix:/path for a socket. With -serve, a free port unless given")
	webDir   = flag.String("web_dir", "", "Serve the client from this directory instead of the embedded copy (for development)")
	startDir = flag.String("dir", os.Getenv("HOME"), "Directory to start shells in")
	shellCmd = flag.String("shell", "", "Shell to run: bash or fish, or a path to one. The default is $SHELL if it's fish, and bash otherwise")
	serve    = flag.Bool("serve", false, "Run as a launcher's server: say how to reach it on stdout, and exit once no window is open or stdin closes")
	app      = flag.Bool("app", false, "Open a window for the console, as an app: start a server for it (with -ssh, on another machine; with -wsl, in WSL), and exit with it. On Windows, it's all console.exe does")
	sshHost  = flag.String("ssh", "", "With -app: run the server on this host over ssh ([user@]host, or a name from ~/.ssh/config), and tunnel to it")
	sshCmd   = flag.String("ssh_console", "", "With -ssh: the console command on the host, if it's not to be copied there")
	wsl      wslFlag
)

func init() {
	flag.Var(&wsl, "wsl", "On Windows: run the server in WSL, the default there; -wsl=name for a distribution other than the default")
}

// wslFlag is -wsl, for the default distribution, or -wsl=name.
type wslFlag struct {
	set    bool
	distro string
}

func (w *wslFlag) String() string   { return w.distro }
func (w *wslFlag) IsBoolFlag() bool { return true }

func (w *wslFlag) Set(v string) error {
	w.set = true
	if v != "true" {
		w.distro = v
	}
	return nil
}

func main() {
	if code, ok := pagerMain(); ok {
		// Shells' programs run this binary as their $PAGER, by a link.
		os.Exit(code)
	}
	flag.Parse()
	// On Windows it's only ever the launcher: there's no server to run.
	if *app || runtime.GOOS == "windows" {
		os.Exit(launch.Run(launchConfig()))
	}
	if *sshHost != "" || wsl.set {
		fmt.Fprintln(os.Stderr, "-ssh and -wsl go with -app")
		os.Exit(2)
	}
	runServer()
}

// launchConfig passes the server's flags given to the launcher on to the
// server: -dir and -shell, and, to one here, -addr and -web_dir.
func launchConfig() launch.Config {
	pass := map[string]bool{"dir": true, "shell": true}
	if *sshHost == "" && !wsl.set && runtime.GOOS != "windows" {
		pass["addr"], pass["web_dir"] = true, true
	}
	var args []string
	flag.Visit(func(f *flag.Flag) {
		if pass[f.Name] {
			args = append(args, "-"+f.Name+"="+f.Value.String())
		}
	})
	return launch.Config{Args: args, SSH: *sshHost, SSHConsole: *sshCmd, WSL: wsl.set, Distro: wsl.distro}
}

// flagSet reports whether the flag was given on the command line.
func flagSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
