package server

import (
	"bufio"
	"cmp"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// MuxVersion is the version of what the app and Mux say to each other,
// besides the sessions' messages.
const MuxVersion = 1

// Mux runs sessions for an app, all over the one connection that its stdin
// and stdout are, until that ends. It exits.
//
// It says it's ready, on a line, past anything that a host's startup files
// may have said. From then on the connection is yamux's, which carries many
// streams, each with its own flow control. The app opens one for each session,
// and its first line says which: "start", a new one, in dir and
// with shell if they're given; or "attach", to session. The rest of the stream
// is as Run's stdin and stdout are. Or it asks for "sessions", and is told
// those running, and the shells that others could run, besides the usual.
func Mux(c Config) {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	// ^C in the app's terminal, or its closing, is for the app, which says
	// goodbye to its sessions through this.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT, syscall.SIGHUP)

	ready, _ := json.Marshal(map[string]any{"type": "ready", "version": MuxVersion})
	os.Stdout.Write(append(ready, '\n'))
	config := yamux.DefaultConfig()
	config.ConnectionWriteTimeout = 30 * time.Second // see the app's connect
	mux, err := yamux.Server(stdio{}, config)
	if err != nil {
		log.Fatal(err)
	}
	var streams sync.WaitGroup
	for {
		s, err := mux.AcceptStream()
		if err != nil {
			break
		}
		streams.Go(func() {
			defer s.Close()
			serveStream(s, c)
		})
	}
	// Sessions may have yet to read the last that came for them.
	time.AfterFunc(time.Second, func() { os.Exit(0) })
	streams.Wait()
	os.Exit(0)
}

// serveStream relays the session that a stream's first line asks for, or
// answers it.
func serveStream(s *yamux.Stream, c Config) {
	in := bufio.NewReader(s)
	line, err := in.ReadBytes('\n')
	if err != nil {
		return
	}
	var ask struct {
		Type, Dir, Shell, Session string
	}
	json.Unmarshal(line, &ask)
	switch ask.Type {
	case "start":
		if ask.Dir != "" {
			c.Dir = ask.Dir
		}
		if ask.Shell != "" {
			c.Shell = ask.Shell
		}
		id, err := startSession(c)
		if err != nil {
			log.Print(err)
			say(s, protocol.Error{Message: err.Error()})
			return
		}
		relay(id, in, s)
	case "attach":
		relay(ask.Session, in, s)
	case "sessions":
		dir, err := socketDir()
		if err != nil {
			say(s, protocol.Error{Message: err.Error()})
			return
		}
		all := slices.DeleteFunc(running(dir), func(i Info) bool { return i.Private })
		json.NewEncoder(s).Encode(map[string]any{
			"type":     "sessions",
			"sessions": all,
			"shells":   otherShells(cmp.Or(c.Shell, defaultShell()), "/etc/shells"),
		})
	default:
		say(s, protocol.Error{Message: "The console there doesn't know " + ask.Type + "."})
	}
}

// stdio is stdin and stdout, as a connection.
type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return os.Stdout.Close() }
