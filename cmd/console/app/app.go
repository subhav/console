// Package app is the console as an app: it serves the web client, and
// relays each connection a page makes to a session of its own: a server
// (console server, see package server) run as a child here, or on another
// machine, over ssh or in WSL. It opens a window onto itself and exits with
// it, or with Serve (console web), waits for a browser.
//
// The app and the server share one binary but no code: the app speaks to a
// server only through its stdin and stdout, and the server knows nothing of
// the app. The isolation test in cmd/console keeps it so.
package app

import (
	"encoding/json"
	"fmt"
	"html"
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
	"syscall"
	"time"
)

// Config says where to run sessions, and how.
type Config struct {
	// Serve is for no window (console web): serve the client until stopped, for a browser.
	Serve bool
	// Addr is where to listen, host:port.
	Addr string
	// Client is the web client's files.
	Client fs.FS
	// Args are the sessions' flags, after console server: -dir and -shell.
	Args []string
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
	sessions := &hosts{config: c}
	// The first session starts now, while the window opens, which says
	// it's connecting, and why not, if it can't.
	first, _ := sessions.relay("")
	first.Start()
	ln, err := net.Listen("tcp", c.Addr)
	if err != nil {
		return failed(err)
	}
	token := NewToken()
	var open windows
	mux := http.NewServeMux()
	mux.Handle("/", Client(c.Client))
	mux.Handle("/ws", Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relay, err := sessions.relay(r.URL.Query().Get("host"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		open.add()
		defer open.remove()
		relay.ServeHTTP(w, r)
	})))
	mux.Handle("GET /sessions", Guard(token, http.HandlerFunc(sessions.serveSessions)))
	mux.Handle("GET /hosts", Guard(token, http.HandlerFunc(sessions.serveHosts)))
	// The window with a session, to the front: only one of the app's own,
	// as no page can raise another's in a browser.
	var shown shown
	mux.Handle("POST /raise", Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(shown.raise(r.URL.Query().Get("session")))
	})))
	// A browser's window, as it goes (closed, reloaded): see windows.goodbye.
	mux.Handle("POST /bye", Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		open.goodbye()
		w.WriteHeader(http.StatusNoContent)
	})))
	// A web page a program asked to open (through $BROWSER), for a
	// browser's window, which can't open one itself without a click.
	mux.Handle("POST /open", Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
		u, err := url.Parse(string(body))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			http.Error(w, "only web pages open", http.StatusBadRequest)
			return
		}
		openURL(u.String())
		w.WriteHeader(http.StatusNoContent)
	})))
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		log.Printf("%v: exiting", <-sig)
		sessions.close()
		os.Exit(0)
	}()
	launch := url.Values{"token": {token}}
	if to := target(c); to != "" {
		launch.Set("to", to) // what the page says it's connecting to
	}
	link := func(page url.Values) string { return fmt.Sprintf("http://%s/#%s", ln.Addr(), page.Encode()) }
	// Another browser's window, as the page asks: see pageFor.
	mux.Handle("POST /new", Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
		openWindow(link(pageFor(launch, string(asked))) + "&app")
		w.WriteHeader(http.StatusNoContent)
	})))

	if c.Serve || !hasDisplay() {
		log.Printf("Open %s", link(launch))
		log.Print(http.Serve(ln, mux))
		return 1
	}
	// The app's windows have the user's accent color; a tab, the console's.
	// A browser tells a page the user's only in an installed web app, so the
	// app does, and its windows look the same in a browser as in a WebView2.
	if color := accentColor(); color != "" {
		launch.Set("accent", color)
	}
	go http.Serve(ln, mux)
	if nativeWindow(c.Client, ln.Addr().String(), launch, c.WindowFile, &shown) {
		log.Print("the window has closed")
		sessions.close()
		return 0
	}
	// A browser's window, which may reload, or lose its connection as the
	// computer sleeps: the app exits once none is open.
	idle := open.watch(windowFirst, windowAfter, windowLost)
	page := link(launch) + "&app"
	log.Printf("Open %s", page)
	openWindow(page)
	<-idle
	log.Print("no window open: exiting")
	sessions.close()
	return 0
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

// nativeOrigin is where a window of the app's own (nativeWindow) has its
// page from, in-process; which may connect, as well as the app's own.
const nativeOrigin = "wails.localhost"

// fromNative reports whether a request is from the page of a window of the
// app's own.
func fromNative(r *http.Request) bool { return r.Header.Get("Origin") == "http://"+nativeOrigin }

// sessionCommand is the command that runs the console where sessions run,
// and what to do if it turns out to be too old.
func sessionCommand(c Config) (command Command, advice string, err error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	switch {
	case c.SSH != "":
		command, advice, err = sshCommand(c)
	case c.WSL || runtime.GOOS == "windows":
		command, advice = wslCommand(c.Distro, exe)
	default:
		command = func(args ...string) *exec.Cmd { return exec.Command(exe, args...) }
	}
	if err != nil {
		return nil, "", err
	}
	run := command
	return func(args ...string) *exec.Cmd {
		cmd := run(args...)
		quiet(cmd)
		return cmd
	}, advice, nil
}

// Sessions runs console sessions with args where sessions run, over ssh
// or in WSL, with this process's stdio. It returns the exit status.
func Sessions(c Config, args []string) int {
	command, _, err := sessionCommand(c)
	if err != nil {
		log.Print(err)
		return 1
	}
	cmd := command(append([]string{"sessions"}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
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

// logTo sets where the app's log, and its sessions', go: stderr, or
// for console.exe with no terminal, which has no stderr, a file in its cache
// directory, app.log, with the time of each line. Begun anew once big.
func logTo() {
	if runtime.GOOS != "windows" || terminal(os.Stderr) {
		return
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		log.SetOutput(io.Discard)
		return
	}
	path := filepath.Join(dir, "raggedy-console", "app.log")
	os.MkdirAll(filepath.Dir(path), 0o755)
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		log.SetOutput(io.Discard)
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.Ltime | log.Lmicroseconds)
}

func terminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// showError opens a window that says what went wrong, and waits for it to
// load, for up to a minute.
func showError(msg string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	defer ln.Close()
	served := make(chan struct{}, 1)
	page := []byte(`<!DOCTYPE html><meta charset="utf-8"><title>Console</title>` +
		`<style>body{font:14px/1.5 system-ui,sans-serif;margin:2em;color:#ddd;background:#1e1e1e}pre{white-space:pre-wrap}</style>` +
		`<h3>The console couldn't open</h3><pre>` + html.EscapeString(msg) + `</pre>`)
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(page)
		select {
		case served <- struct{}{}:
		default:
		}
	}))
	if !openWindow("http://" + ln.Addr().String() + "/") {
		return
	}
	select {
	case <-served:
		time.Sleep(time.Second) // for the rest of the page
	case <-time.After(time.Minute):
	}
}
