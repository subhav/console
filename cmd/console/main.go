// The icon of console.exe, in Explorer and on its window (whose class has
// the program's icon, IDI_APPLICATION): from web/static/console.ico.
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64,arm64

// Command console is the Raggedy Console: a server that serves its web
// client, and a session for each page, which runs a shell (see packages
// relay and server); and a launcher that opens that client in a window of
// its own, for sessions here or on another machine (see package launch).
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
	"io/fs"
	"os"
	"runtime"

	"github.com/raggedy/console/cmd/console/launch"
	"github.com/raggedy/console/web"
)

var (
	addr     = flag.String("addr", "127.0.0.1:14501", "Address to listen on, host:port. With -app, the launcher's, a free port unless given")
	webDir   = flag.String("web_dir", "", "Serve the client from this directory instead of the embedded copy (for development)")
	startDir = flag.String("dir", os.Getenv("HOME"), "Directory to start shells in")
	shellCmd = flag.String("shell", "", "Shell to run: bash or fish, or a path to one. The default is $SHELL if it's fish, and bash otherwise")
	stdio    = flag.Bool("stdio", false, "Run one session on stdin and stdout, a JSON message per line, for a launcher (-app) to relay; exit with its shell, or once stdin closes")
	app      = flag.Bool("app", false, "Open a window for the console, as an app: run its shells (console -stdio) here, or with -ssh on another machine, or with -wsl in WSL, and exit with the window. On Windows, it's all console.exe does")
	sshHost  = flag.String("ssh", "", "With -app: run the shells on this host over ssh ([user@]host, or a name from ~/.ssh/config)")
	sshCmd   = flag.String("ssh_console", "", "With -ssh: the console command on the host, if it's not to be copied there")
	wsl      wslFlag
)

func init() {
	flag.Var(&wsl, "wsl", "With -app: run the shells in WSL, from Windows, the default there; -wsl=name for a distribution other than the default")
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

// sessionArgs are the flags for shells given, to pass on to sessions:
// -dir and -shell. Those not given are left to the session, whose home
// directory, on another machine, may be another.
func sessionArgs() []string {
	var args []string
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "dir" || f.Name == "shell" {
			args = append(args, "-"+f.Name+"="+f.Value.String())
		}
	})
	return args
}

func launchConfig() launch.Config {
	where := "127.0.0.1:0"
	if flagSet("addr") {
		where = *addr
	}
	return launch.Config{Addr: where, Client: client(), Args: sessionArgs(), SSH: *sshHost, SSHConsole: *sshCmd, WSL: wsl.set, Distro: wsl.distro}
}

// client is the web client's files: those built in, or with -web_dir,
// those on disk.
func client() fs.FS {
	if *webDir != "" {
		return os.DirFS(*webDir)
	}
	return web.FS
}

// flagSet reports whether the flag was given on the command line.
func flagSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
