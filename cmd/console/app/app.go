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
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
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
	// Shortcut is the user's, by its name, that the first window opens; or "".
	Shortcut string
	// Alone keeps this app apart from one that's running, as it has settings
	// that hold for all its windows. Otherwise the one running opens the
	// window, and this one exits (see single.go).
	Alone bool
	// SSH is the host to run sessions on, over ssh, if not here.
	SSH string
	// SSHConsole is the console command there, if it's not to be copied.
	SSHConsole string
	// WSL is for sessions in WSL, from Windows.
	WSL bool
	// Distro is the WSL distribution, or "" for the default, which Run finds
	// the name of.
	Distro string
	// Here is for sessions on this computer, even if the settings have another host.
	Here bool

	// start is the shortcut's place, which Run finds.
	start place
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
	srv.folders.path = configFile("folders.json")
	srv.conversations.path = configFile("conversations.json")
	srv.phones = &phones{file: configFile("phones.json"), addr: c.PhoneAddr}
	distros := wslDistros()
	c = c.openOn(srv.settings.app().Host, distros)
	switch {
	case c.WSL && c.Distro == "" && len(distros) > 0:
		c.Distro = distros[0]
	case c.Distro != "" && !slices.Contains(distros, c.Distro):
		distros = append(distros, c.Distro) // it may yet be there
	}
	if c.Shortcut != "" {
		if c.start = shortcutPlace(srv.settings.app().Shortcuts, c, distros); c.start == (place{}) {
			log.Printf("there's no shortcut %q", c.Shortcut)
		}
	}
	sessions := &hosts{config: c, settings: &srv.settings, distros: distros}
	srv.sessions = sessions
	var native *native
	if window {
		native = newNative(c, srv) // or the app running opens the window, and this one exits
	}
	// The first session starts now, while the window opens, which says
	// it's connecting, and why not, if it can't.
	relay, _ := sessions.relay("")
	if c.Attach == "" && c.start == (place{}) {
		relay.Start()
	}
	go exitOnSignal(sessions)
	srv.settings.used = append(srv.settings.used, func(set appSettings) { srv.usePhones(set) })
	if set := srv.settings.app(); set.experimentOn("phone") {
		if err := srv.usePhones(set); err != nil {
			log.Printf("phones can't be served: %v", err)
		}
	}

	page := launch{Place: c.host()}
	watchShortcuts(srv, window)
	if window {
		// The app's windows have the user's accent color; a tab, the console's.
		// A browser tells a page the user's only in an installed web app, so the
		// app does, and its windows look the same in a browser as in a WebView2.
		page.Accent = accentColor()
		page.VSCode = vsCode() != ""
		desktopLook(&page)
	}
	if native != nil {
		native.run(page)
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
	page.Token = srv.token
	switch {
	case window:
		page.App = "window"
	case c.AppWindow:
		page.App = "tab"
	}
	link := func(at place) string {
		return fmt.Sprintf("http://%s/#%s", ln.Addr(), page.withPlace(at).query().Encode())
	}
	srv.openPage = func(at place) { openWindow(link(at)) }

	first := link(c.first())
	log.Printf("Open %s", first)
	if !window {
		log.Print(http.Serve(ln, srv.portHandler()))
		return 1
	}
	go http.Serve(ln, srv.portHandler())
	// A browser's window, which may reload, or lose its connection as the
	// computer sleeps: the app exits once none is open.
	idle := srv.open.watch(windowFirst, windowAfter, windowLost)
	openWindow(first)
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

// first is where c's first window is, if it's to attach to something, or open a
// shortcut: only that one, not those opened from it.
func (c Config) first() place {
	if c.Attach == "" {
		return c.start
	}
	at := c.host()
	at.Session = c.Attach
	return at
}

// place is where c's first shell starts, or the session it attaches to: for
// the app that's running to open a window there. It's in folder, unless c says.
func (c Config) place(folder string) place {
	if c.start != (place{}) {
		return c.start
	}
	at := c.host() // the app that's running may be for another
	at.Dir, at.Session = cmp.Or(folder, "~"), c.Attach
	for _, arg := range c.Args {
		if dir, ok := strings.CutPrefix(arg, "-dir="); ok {
			if c.SSH == "" && runtime.GOOS != "windows" && dir != "" && dir[0] != '~' {
				dir, _ = filepath.Abs(dir) // from here, not from where the other was launched
			}
			at.Dir = dir
		}
	}
	return at
}

// openOn is c for the host that the user has windows open on, by its name, if c doesn't
// say where. Another computer isn't where a folder is that c names, or a session.
func (c Config) openOn(host string, distros []string) Config {
	switch {
	case host == "" || c.SSH != "" || c.WSL || c.Here:
	case slices.Contains(distros, host):
		c.WSL, c.Distro = true, host
	case c.Attach == "" && len(c.Args) == 0:
		c.SSH = host
	}
	return c
}

// host is where sessions run: with no name, if that's this computer.
func (c Config) host() place {
	switch {
	case c.SSH != "":
		return place{Host: c.SSH, To: c.SSH}
	case c.WSL:
		return place{Host: inDistro + c.Distro, To: cmp.Or(c.Distro, viaWSL)}
	}
	return place{Host: thisHost}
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
