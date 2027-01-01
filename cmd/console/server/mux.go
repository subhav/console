package server

import (
	"bufio"
	"cmp"
	"context"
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
	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

// MuxVersion is the version of what the app and Mux say to each other,
// besides the sessions' messages.
const MuxVersion = 1

// Mux runs sessions for an app, all over the one connection that its stdin
// and stdout are, until that ends. It exits.
//
// It first prints a line saying it's ready, as the host's startup files may have
// printed something before that. From then on the connection is yamux's, which
// carries many streams, each with its own flow control.
//
// The app opens a stream for each thing it asks for, and the stream's first line
// says what, by its type:
//
//   - "start" starts a session (sessionOptions), and "attach" joins one that's
//     running. The rest of the stream is as Run's stdin and stdout are.
//   - "sessions" lists the running sessions, the host's shells, and which shell
//     is the default.
//   - "watch" lists the sessions again each time they change (watch.go).
//   - "open" opens a file on the host, and "read" sends its bytes.
//   - "listening" says whether a program here listens on a port, and "connect"
//     connects to it.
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
		Type, Session, URI string
		Look               string // for "conversations"
		Path               string // for "folders"
		Port               int
		sessionOptions     // for "start"
	}
	json.Unmarshal(line, &ask)
	switch ask.Type {
	case "start":
		id, err := startSession(ask.applyTo(c))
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
		shells, usual := installedShells(cmp.Or(ask.applyTo(c).Shell, defaultShell()), "/etc/shells")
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
	case "conversations":
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			io.Copy(io.Discard, in)
			cancel() // nobody waits for it now
		}()
		found, known := host.Conversations(ctx, cmp.Or(c.Agent, defaultAgent), absolute(ask.Dir), ask.Look)
		if !known {
			say(s, protocol.Error{Message: "where this agent keeps its conversations isn't known"})
			return
		}
		json.NewEncoder(s).Encode(map[string]any{"type": "conversations", "conversations": found})
	case "folders":
		found := session.Folders(absolute(ask.Dir), ask.Path)
		json.NewEncoder(s).Encode(map[string]any{"type": "folders", "folders": append([]string{}, found...)})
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

// sessionOptions are what the app asks for in a new session. Any that are empty
// are as this server's own flags say.
type sessionOptions struct {
	Dir   string
	Shell string
	// PreferredShells are for if Shell is empty: the first that this host has.
	PreferredShells []string
	// Agent asks for a coding agent in place of a shell.
	Agent bool
	// KeepOutput and KeepClosed are as in Config.
	KeepOutput, KeepClosed int
}

// applyTo returns c with the options set in it.
func (o sessionOptions) applyTo(c Config) Config {
	c.Dir = cmp.Or(o.Dir, c.Dir)
	if o.Shell != "" {
		c.Shell = o.Shell
	} else if i := slices.IndexFunc(o.PreferredShells, canRun); i >= 0 {
		c.Shell = o.PreferredShells[i]
	}
	c.AgentSession = o.Agent
	c.KeepOutput, c.KeepClosed = o.KeepOutput, o.KeepClosed
	return c
}

// canRun reports whether this host has a shell, and sessions know how to run it.
func canRun(sh string) bool {
	_, err := exec.LookPath(sh)
	return err == nil && shell.Kind(sh) != ""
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
