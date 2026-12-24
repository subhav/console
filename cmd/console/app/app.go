// Package app is the console as an app: it serves the web client, and
// relays each connection a page makes to a session of its own, through a
// server (console server -mux, see package server) that it runs once for each
// host: a child here, or on another machine, over ssh or in WSL. It opens a
// window onto itself and exits with it, or with Serve (console web), waits for
// a browser.
//
// The app and the server share one binary but no code: the app speaks to a
// server only through its stdin and stdout, and the server knows nothing of
// the app. The isolation test in cmd/console keeps it so.
package app

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// Config says where to run sessions, and how.
type Config struct {
	// Serve is for no window (console web): serve the client until stopped, for a browser.
	Serve bool
	// AppWindow, with Serve, has the page in a browser's tab be as in a
	// window of the app's, to work on that.
	AppWindow bool
	// Addr is where to listen, host:port.
	Addr string
	// Client is the web client's files.
	Client fs.FS
	// Args are the sessions' flags, after console server: -dir and -shell.
	Args []string
	// Attach is the session the first window attaches to, "all" for each
	// that's detached, or "" for a new one.
	Attach string
	// Alone is for an app of its own, though one is running: what else it's
	// told holds for every window it opens. Otherwise that one opens this
	// one's window (see native.go).
	Alone bool
	// SSH is the host to run sessions on, over ssh, if not here.
	SSH string
	// SSHConsole is the console command there, if it's not to be copied.
	SSHConsole string
	// WSL is for sessions in WSL, from Windows: which is the default for
	// the app on Windows, which can't run them itself.
	WSL bool
	// Distro is the WSL distribution, or "" for the default.
	Distro string
	// WindowFile is where the window's place is kept, or "" for the
	// user's config directory.
	WindowFile string
}

// Run runs the app: a window, and a session for each page in it, and the
// app's life is the window's; or with c.Serve, sessions for a browser's
// pages, until stopped. It returns the exit status.
func Run(c Config) int {
	log.SetFlags(0)
	logTo()
	if c.WindowFile == "" {
		c.WindowFile = defaultWindowFile()
	}
	var native *native
	if !c.Serve && hasDisplay() {
		c.Client = desktopIcons(c.Client)
		native = newNative(c) // or the app running opens the window, and this one exits
	}
	sessions := &hosts{config: c}
	// The first session starts now, while the window opens, which says
	// it's connecting, and why not, if it can't.
	first, _ := sessions.relay("")
	if c.Serve || c.Attach == "" {
		first.Start()
	}
	ln, err := net.Listen("tcp", c.Addr)
	if err != nil {
		return failed(err)
	}
	ln = sameUser(ln)
	go exitOnSignal(sessions)

	// What the page is launched with: see launch in web/src/app.js.
	srv := &server{sessions: sessions, client: c.Client, token: rand.Text()}
	launch := url.Values{"token": {srv.token}}
	if to := target(c); to != "" {
		launch.Set("to", to)
	}
	if local := localName(c); local != "" {
		launch.Set("local", local)
	}
	link := func(page url.Values) string { return fmt.Sprintf("http://%s/#%s", ln.Addr(), page.Encode()) }
	srv.openPage = func(asked string) { openWindow(link(pageFor(launch, asked)) + "&app") }

	if c.Serve || !hasDisplay() {
		if c.AppWindow {
			launch.Set("app", "tab") // see launch in web/src/app.js
		}
		log.Printf("Open %s", link(launch))
		log.Print(http.Serve(ln, srv.handler()))
		return 1
	}
	// The app's windows have the user's accent color; a tab, the console's.
	// A browser tells a page the user's only in an installed web app, so the
	// app does, and its windows look the same in a browser as in a WebView2.
	if color := accentColor(); color != "" {
		launch.Set("accent", color)
	}
	if gtk3Look() {
		launch.Set("gtk", "3") // whose themes have their own contrast
	} else if highContrast() {
		launch.Set("contrast", "")
	}
	if vsCode() != "" {
		launch.Set("vscode", "")
	}
	go http.Serve(ln, srv.handler())
	if native != nil {
		native.run(ln.Addr().String(), launch, &sessions.shown)
		log.Print("the window has closed")
		sessions.close()
		return 0
	}
	// A browser's window, which may reload, or lose its connection as the
	// computer sleeps: the app exits once none is open.
	idle := srv.open.watch(windowFirst, windowAfter, windowLost)
	page := link(pageFor(launch, c.attaching())) + "&app"
	log.Printf("Open %s", page)
	openWindow(page)
	<-idle
	log.Print("no window open: exiting")
	sessions.close()
	return 0
}

func exitOnSignal(sessions *hosts) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	log.Printf("%v: exiting", <-sig)
	sessions.close()
	os.Exit(0)
}

// pageFor is what to launch another window's page with: launch, and what
// the page that asks for it says (asked, a query): the host, and what to
// call it (to), and the directory to start in, and the shell, or the session
// to attach to.
// The accent color, if launch has it, is as it is now.
func pageFor(launch url.Values, asked string) url.Values {
	page := url.Values{}
	for name, value := range launch {
		page[name] = value
	}
	q, _ := url.ParseQuery(asked)
	for _, name := range []string{"host", "to", "dir", "shell", "session"} {
		if q.Has(name) {
			page.Set(name, q.Get(name))
		}
	}
	if page.Has("accent") {
		page.Set("accent", accentColor())
	}
	return page
}

// attaching is what c's first window attaches to, as pageFor has it: only
// that one, not those opened from it.
func (c Config) attaching() string {
	if c.Attach == "" {
		return ""
	}
	return url.Values{"session": {c.Attach}}.Encode()
}

// place is where c's first shell starts, or the session it attaches to, for
// the app running to open a window there: as pageFor has it.
func (c Config) place() url.Values {
	place := url.Values{"host": {thisHost}, "to": {target(c)}, "dir": {"~"}}
	if c.SSH != "" {
		place.Set("host", c.SSH)
	}
	for _, arg := range c.Args {
		if dir, ok := strings.CutPrefix(arg, "-dir="); ok {
			if c.SSH == "" && runtime.GOOS != "windows" && dir != "" && dir[0] != '~' {
				dir, _ = filepath.Abs(dir) // from here, not from where the other was launched
			}
			place.Set("dir", dir)
		}
	}
	if c.Attach != "" {
		place.Set("session", c.Attach)
	}
	return place
}

// target is where sessions run, as the page names it: a host, WSL, or ""
// for here.
func target(c Config) string {
	switch {
	case c.SSH != "":
		return c.SSH
	case c.Distro != "":
		return c.Distro + " in WSL"
	case c.WSL || runtime.GOOS == "windows":
		return "WSL"
	}
	return ""
}

// localName is target for this machine, wherever sessions run.
func localName(c Config) string {
	c.SSH = ""
	return target(c)
}

// hasDisplay reports whether there's a display to open a window on: not on
// Linux with neither X nor Wayland, as over ssh.
func hasDisplay() bool {
	switch {
	case runtime.GOOS == "windows",
		runtime.GOOS == "darwin" && os.Getenv("SSH_CONNECTION") == "",
		os.Getenv("DISPLAY") != "", os.Getenv("WAYLAND_DISPLAY") != "":
		return true
	}
	log.Print("no display to open a window on: serving, for a browser")
	return false
}

// A remote is the console where sessions run.
type remote struct {
	run    Command
	advice string // what to do if it's too old
	// send, if it's set, sends the console to one that says, when run, that
	// it's absent; or has it run another, and returns the advice for that.
	send func(a absent, to io.Writer) (advice string, err error)
}

// supply answers one that said it's absent.
func (r *remote) supply(said []byte, to io.Writer) error {
	var a absent
	json.Unmarshal(said, &a)
	if r.send == nil {
		return fmt.Errorf("the console didn't start: it said %s", said)
	}
	advice, err := r.send(a, to)
	r.advice = advice
	return err
}

// output runs the console with args, and gives each line it writes to line.
func (r *remote) output(args []string, stderr io.Writer, line func([]byte)) error {
	cmd := r.run(args...)
	quiet(cmd)
	cmd.Stderr = stderr
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		return err
	}
	for from := bufio.NewReader(out); ; {
		l, err := from.ReadBytes('\n')
		if isAbsent(l) {
			if err := r.supply(l, in); err != nil {
				log.Print(err)
				in.Close()
			}
		} else if len(l) > 0 {
			line(l)
		}
		if err != nil {
			break
		}
	}
	in.Close()
	return cmd.Wait()
}

// isAbsent reports whether a line is an absent.
func isAbsent(line []byte) bool { return bytes.HasPrefix(line, []byte(`{"type":"absent"`)) }

// remoteConsole is the console where sessions run.
func remoteConsole(c Config) (*remote, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	var r *remote
	switch {
	case c.SSH != "":
		r = sshCommand(c)
	case c.WSL || runtime.GOOS == "windows":
		command, advice := wslCommand(c.Distro, exe)
		r = &remote{run: command, advice: advice}
	default:
		r = &remote{run: func(args ...string) *exec.Cmd { return exec.Command(exe, args...) }}
	}
	return r, nil
}

// Sessions runs console sessions with args where sessions run, over ssh
// or in WSL, and writes what it does. It returns the exit status.
func Sessions(c Config, args []string) int {
	r, err := remoteConsole(c)
	if err != nil {
		log.Print(err)
		return 1
	}
	cmd := append([]string{"sessions"}, args...)
	err = r.output(cmd, os.Stderr, func(line []byte) { os.Stdout.Write(line) })
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	if err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

// failed reports an error, and returns the exit status. With no terminal
// to say it in, as from a shortcut, it says it in a window.
func failed(err error) int {
	log.Print(err)
	if !terminal(os.Stderr) {
		showError(err.Error())
	}
	return 1
}
