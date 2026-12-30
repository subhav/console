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
	"cmp"
	"crypto/rand"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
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
	// PhoneAddr is where to listen for phones, host:port, if the settings have any.
	PhoneAddr string
	// Client is the web client's files.
	Client fs.FS
	// Args are the sessions' flags, after console server: -dir and -shell.
	Args []string
	// Attach is the session the first window attaches to, "all" for each
	// that's detached, or "" for a new one.
	Attach string
	// Alone keeps this app apart from one that's running, as it has settings
	// that hold for all its windows. Otherwise the one running opens the
	// window, and this one exits (see single.go).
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
}

// Run opens a window, with a session for each page in it, and returns once all
// the app's windows have closed; or with c.Serve, serves a browser's pages until
// stopped. It returns the exit status.
func Run(c Config) int {
	log.SetFlags(0)
	logTo()
	window := !c.Serve && hasDisplay()
	if window {
		c.Client = desktopIcons(c.Client)
	}
	srv := &server{client: c.Client, settings: settingsFile{path: configFile("settings.json")}}
	srv.phones = &phones{file: configFile("phones.json"), addr: c.PhoneAddr}
	sessions := &hosts{config: c, settings: &srv.settings}
	srv.sessions = sessions
	var native *native
	if window {
		native = newNative(c, srv) // or the app running opens the window, and this one exits
	}
	// The first session starts now, while the window opens, which says
	// it's connecting, and why not, if it can't.
	first, _ := sessions.relay("")
	if c.Attach == "" {
		first.Start()
	}
	go exitOnSignal(sessions)
	srv.settings.used = append(srv.settings.used, func(set appSettings) { srv.usePhones(set) })
	if set := srv.settings.app(); set.tries("phone") {
		if err := srv.usePhones(set); err != nil {
			log.Printf("phones can't be served: %v", err)
		}
	}

	// What the page is launched with: see launch in web/src/app.js.
	launch := url.Values{}
	if to := target(c); to != "" {
		launch.Set("to", to)
	}
	if local := localName(c); local != "" {
		launch.Set("local", local)
	}
	if window {
		// The app's windows have the user's accent color; a tab, the console's.
		// A browser tells a page the user's only in an installed web app, so the
		// app does, and its windows look the same in a browser as in a WebView2.
		if color := accentColor(); color != "" {
			launch.Set("accent", color)
		}
		desktopLook(launch)
		if vsCode() != "" {
			launch.Set("vscode", "")
		}
	}
	if native != nil {
		native.run(launch)
		log.Print("the window has closed")
		sessions.close()
		return 0
	}

	// A browser's pages, on a port.
	ln, err := net.Listen("tcp", c.Addr)
	if err != nil {
		return failed(err)
	}
	ln = sameUser(ln)
	srv.token = rand.Text()
	launch.Set("token", srv.token)
	link := func(page url.Values) string { return fmt.Sprintf("http://%s/#%s", ln.Addr(), page.Encode()) }
	srv.openPage = func(asked string) { openWindow(link(pageFor(launch, asked)) + "&app") }

	if !window {
		if c.AppWindow {
			launch.Set("app", "tab") // see launch in web/src/app.js
		}
		log.Printf("Open %s", link(pageFor(launch, c.attaching())))
		log.Print(http.Serve(ln, srv.portHandler()))
		return 1
	}
	go http.Serve(ln, srv.portHandler())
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

// pageFor is what to launch another window's page with: launch, with the accent
// color as it is now, if it has that; and from asked, a query by the page that
// wants the window, the host, what to call it (to), and the directory and shell to
// start in, or the session to attach to, or the agent's conversation to show.
func pageFor(launch url.Values, asked string) url.Values {
	page := maps.Clone(launch)
	q, _ := url.ParseQuery(asked)
	for _, name := range []string{"host", "to", "dir", "shell", "session", "agent"} {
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

// place is where c's first shell starts, or the session it attaches to, as
// pageFor has it: for the app that's running to open a window there. It's in
// folder, unless c says.
func (c Config) place(folder string) url.Values {
	place := url.Values{"host": {thisHost}, "to": {target(c)}, "dir": {cmp.Or(folder, "~")}}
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
	case c.inWSL():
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

// failed reports an error, and returns the exit status. With no terminal
// to say it in, as from a shortcut, it says it in a window.
func failed(err error) int {
	log.Print(err)
	if !terminal(os.Stderr) {
		showError(err.Error())
	}
	return 1
}
