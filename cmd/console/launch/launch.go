// Package launch opens a window for the console, as an app: its shells run
// here, or on another machine, over ssh or in WSL, each as a child, console
// -stdio, whose session it relays to the window's page (see package relay).
// It keeps the window's place, and exits with the window.
//
// Neither the server nor the relay knows of launchers: whatever runs a
// command can run a session.
package launch

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/raggedy/console/cmd/console/relay"
)

// Config says where to run sessions, and how.
type Config struct {
	// Addr is where the launcher listens for its window, host:port.
	Addr string
	// Client is the web client's files, for the window's page.
	Client fs.FS
	// Args are the sessions' flags, after -stdio: -dir and -shell.
	Args []string
	// SSH is the host to run sessions on, over ssh, if not here.
	SSH string
	// SSHConsole is the console command there, if it's not to be copied.
	SSHConsole string
	// WSL is for sessions in WSL, from Windows: which is the default for
	// a launcher on Windows, which can't run them itself.
	WSL bool
	// Distro is the WSL distribution, or "" for the default.
	Distro string
	// WindowFile is where the window's place is kept, or "" for the
	// user's config directory.
	WindowFile string
}

// Run runs the launcher: a window, and a session for it, and the launcher's
// life is the window's. It returns the exit status.
func Run(c Config) int {
	log.SetFlags(0)
	logTo()
	if c.WindowFile == "" {
		c.WindowFile = defaultWindowFile()
	}
	command, advice, err := sessionCommand(c)
	if err != nil {
		return failed(err)
	}
	sessions := &relay.Relay{Command: command, Advice: advice, Origins: []string{nativeOrigin}}
	// The first session starts now, while the window opens; and if it
	// can't, it says why before there's a window.
	if err := sessions.Start(); err != nil {
		return failed(err)
	}
	ln, err := net.Listen("tcp", c.Addr)
	if err != nil {
		return failed(err)
	}
	token := relay.NewToken()
	var open windows
	mux := http.NewServeMux()
	mux.Handle("/", relay.Client(c.Client))
	mux.Handle("/ws", relay.Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		open.add()
		defer open.remove()
		sessions.ServeHTTP(w, r)
	})))
	// A browser's window, as it goes (closed, reloaded): see windows.goodbye.
	mux.Handle("POST /bye", relay.Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		open.goodbye()
		w.WriteHeader(http.StatusNoContent)
	})))
	// A browser's window, as it moves: where to open the next.
	mux.Handle("POST /window", relay.Guard(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b Bounds
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&b); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := saveWindow(c.WindowFile, b); err != nil {
			log.Println("keeping the window's place:", err)
		}
		w.WriteHeader(http.StatusNoContent)
	})))
	go http.Serve(ln, mux)
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		log.Printf("%v: exiting", <-sig)
		os.Exit(0) // and sessions, their stdin closed, exit too
	}()

	where := ln.Addr().String()
	if nativeWindow(c.Client, where, token, c.WindowFile) {
		log.Print("the window has closed")
		return 0
	}
	// A browser's window, which may reload, or lose its connection as the
	// computer sleeps: the launcher exits once none is open.
	idle := open.watch(windowFirst, windowAfter, windowLost)
	url := fmt.Sprintf("http://%s/#token=%s&app", where, token)
	if b, ok := loadWindow(c.WindowFile); ok {
		url += "&window=" + b.String()
	}
	log.Printf("Open %s", url)
	openWindow(url)
	<-idle
	log.Print("no window open: exiting")
	return 0
}

// nativeOrigin is where a window of the launcher's own (nativeWindow) has
// its page from, in-process; which may connect, as well as the launcher's.
const nativeOrigin = "wails.localhost"

// sessionCommand is the command that runs a session, and what to do if the
// console it runs turns out to be too old.
func sessionCommand(c Config) (command func() *exec.Cmd, advice string, err error) {
	args := append([]string{"-stdio"}, c.Args...)
	exe, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	switch {
	case c.SSH != "":
		command, advice, err = sshCommand(c, args)
	case c.WSL || runtime.GOOS == "windows":
		command, advice = wslCommand(c.Distro, exe, args)
	default:
		command = func() *exec.Cmd { return exec.Command(exe, args...) }
	}
	if err != nil {
		return nil, "", err
	}
	run := command
	return func() *exec.Cmd {
		cmd := run()
		quiet(cmd)
		return cmd
	}, advice, nil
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

// logTo sets where the launcher's log, and its sessions', go: stderr, or
// for console.exe with no terminal, which has no stderr, a file in its cache
// directory, launcher.log, with the time of each line. Begun anew once big.
func logTo() {
	if runtime.GOOS != "windows" || terminal(os.Stderr) {
		return
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		log.SetOutput(io.Discard)
		return
	}
	path := filepath.Join(dir, "raggedy-console", "launcher.log")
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
