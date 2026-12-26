// Package app is the console as an app: it serves the web client, and
// relays each connection a page makes to a session of its own, through a
// server (console server -mux, see package server) that it runs once.
//
// The app and the server share one binary but no code: the app speaks to a
// server only through its stdin and stdout, and the server knows nothing of
// the app. The isolation test in cmd/console keeps it so.
package app

import (
	"crypto/rand"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
)

// Config says where to run sessions, and how.
type Config struct {
	// Addr is where to listen, host:port.
	Addr string
	// Client is the web client's files.
	Client fs.FS
	// Args are the sessions' flags, after console server: -dir and -shell.
	Args []string
}

// Run serves a browser's pages, with a session for each, until it's stopped. It
// returns the exit status.
func Run(c Config) int {
	log.SetFlags(0)
	sessions := &Relay{Console: func() (*remote, error) { return remoteConsole(c) }, Args: c.Args}
	// The first session starts now, while the window opens, which says
	// it's connecting, and why not, if it can't.
	sessions.Start()
	ln, err := net.Listen("tcp", c.Addr)
	if err != nil {
		return failed(err)
	}
	go exitOnSignal(sessions)

	// What the page is launched with: see launch in web/src/app.js.
	srv := &server{sessions: sessions, client: c.Client, token: rand.Text()}
	launch := url.Values{"token": {srv.token}}

	log.Printf("Open http://%s/#%s", ln.Addr(), launch.Encode())
	log.Print(http.Serve(ln, srv.handler()))
	return 1
}

func exitOnSignal(sessions *Relay) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	log.Printf("%v: exiting", <-sig)
	sessions.Close()
	os.Exit(0)
}

// failed reports an error, and returns the exit status.
func failed(err error) int {
	log.Print(err)
	return 1
}
