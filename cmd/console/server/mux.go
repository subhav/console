package server

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/raggedy/console/cmd/console/host"
	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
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
// with shell if they're given, or with a coding agent (agent.go); or "attach", to session. The rest of the stream
// is as Run's stdin and stdout are. Or it asks for "sessions", and is told
// those running, and the shells there are, and which of them is the usual; or to
// "watch" them, and is told each time they change (watch.go); to
// "open" a file, or to "read" one, whose bytes follow the answer; or
// of a port, whether a program here is "listening", or to "connect" to it.
func Mux(c Config) {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	// ^C in the app's terminal, or its closing, is for the app, which says
	// goodbye to its sessions through this.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT, syscall.SIGHUP)

	go host.About() // which can take a while, to have it by the first session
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
		Type, Dir, Shell, Session, URI string
		Port                           int
		Agent                          bool
		Usual                          usual
	}
	json.Unmarshal(line, &ask)
	switch ask.Type {
	case "start":
		c = ask.Usual.over(c)
		c.Dir, c.Shell = cmp.Or(ask.Dir, c.Dir), cmp.Or(ask.Shell, c.Shell)
		c.AgentSession = ask.Agent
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
		all := slices.DeleteFunc(running(dir), private)
		home, _ := os.UserHomeDir()
		shells, usual := installedShells(cmp.Or(ask.Usual.over(c).Shell, defaultShell()), "/etc/shells")
		json.NewEncoder(s).Encode(map[string]any{"type": "sessions", "sessions": all, "shells": shells, "shell": usual, "home": home})
	case "watch":
		dir, err := socketDir()
		if err != nil {
			say(s, protocol.Error{Message: err.Error()})
			return
		}
		gone := make(chan struct{})
		go func() {
			defer close(gone)
			io.Copy(io.Discard, in)
		}()
		watch(dir, gone, func(all []Info) {
			json.NewEncoder(s).Encode(map[string]any{"type": "sessions", "sessions": slices.DeleteFunc(all, private)})
		})
	case "open":
		var link host.Link
		json.Unmarshal(line, &link)
		answerOpen(s, link)
	case "read":
		kind, data, err := host.Read(ask.URI)
		if err != nil {
			say(s, protocol.Error{Message: err.Error()})
			return
		}
		json.NewEncoder(s).Encode(map[string]string{"type": "read", "kind": kind})
		s.Write(data)
	case "listening":
		if !listening(ask.Port) {
			say(s, protocol.Error{Message: notListening(ask.Port)})
			return
		}
		io.WriteString(s, message("listening"))
	case "connect":
		conn, err := dialHere(ask.Port)
		if err != nil {
			say(s, protocol.Error{Message: err.Error()})
			return
		}
		io.WriteString(s, message("connect"))
		defer conn.Close()
		go func() {
			io.Copy(conn, in)
			conn.CloseWrite() // it has no more to say, but may still listen
		}()
		io.Copy(s, conn)
	default:
		say(s, protocol.Error{Message: "The console there doesn't know " + ask.Type + "."})
	}
}

func private(i Info) bool { return i.Private }

// usual is how the user has new sessions be, by the app's settings, where what
// asks for one doesn't say.
type usual struct {
	Folder, Shell          string
	KeepOutput, KeepClosed int // see Config
}

// over is c with what the user has set. They may have a shell set that this
// host hasn't: then it's as if they hadn't.
func (u usual) over(c Config) Config {
	if _, err := exec.LookPath(u.Shell); err == nil && shell.Kind(u.Shell) != "" {
		c.Shell = u.Shell
	}
	c.Dir = cmp.Or(u.Folder, c.Dir)
	c.KeepOutput, c.KeepClosed = u.KeepOutput, u.KeepClosed
	return c
}

// answerOpen opens a file, and says how that went: or if it's a program, that
// it is, for the user to be asked.
func answerOpen(out io.Writer, link host.Link) {
	opened := make(chan error, 1)
	go func() { opened <- host.Open(link) }()
	var err error
	select {
	case err = <-opened:
	case <-time.After(openWithin):
		// It's open, most likely, in what won't return till it's closed.
	}
	if p, ok := errors.AsType[*host.ProgramError](err); ok {
		json.NewEncoder(out).Encode(map[string]string{"type": "open", "program": p.Path})
	} else if err != nil {
		say(out, protocol.Error{Message: err.Error()})
	} else {
		io.WriteString(out, message("open"))
	}
}

// openWithin is how long an application has to say that it can't open a file.
const openWithin = 5 * time.Second

// dialHere connects to a port of this machine's own, at either of the
// addresses that localhost is.
func dialHere(port int) (*net.TCPConn, error) {
	conn, err := net.DialTCP("tcp", nil, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		conn, err = net.DialTCP("tcp", nil, &net.TCPAddr{IP: net.IPv6loopback, Port: port})
	}
	if err != nil {
		return nil, errors.New(notListening(port))
	}
	return conn, nil
}

func notListening(port int) string { return fmt.Sprintf("Nothing there is listening on port %d", port) }

// listening reports whether a program here has a port, at localhost or at any
// address: whether it's taken, as one that waits for a browser to come back from
// signing in may take a connection, to see, for that. (macOS lets one have it at
// localhost where another has it at any.)
func listening(port int) bool {
	return slices.ContainsFunc([]string{"127.0.0.1", "::1", "0.0.0.0", "::"}, func(a string) bool {
		ln, err := net.Listen("tcp", net.JoinHostPort(a, strconv.Itoa(port)))
		if err == nil {
			ln.Close()
		}
		// One that's only root's to have can't be tried.
		return errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.EACCES)
	})
}

// stdio is stdin and stdout, as a connection.
type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return os.Stdout.Close() }
