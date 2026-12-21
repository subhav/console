// Package server is the console's server (console server): it runs
// sessions (see package session), here or on another machine, each in a
// process of its own, which outlives the connections to it. The app (see
// package app) runs a server for each of a page's connections, which
// starts a session, or attaches to one already running, and relays it over
// stdin and stdout, a JSON message per line.
//
// The server and the app share one binary but no code: the server never
// serves HTTP or loads the client, and the app never runs a shell. The
// isolation test in cmd/console keeps it so.
package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/internal/shell"
)

// Config says how to run shells, and which session to attach to.
type Config struct {
	// Dir is where shells start.
	Dir string
	// Shell is the shell to run: bash or fish, or a path to one; "" for
	// the user's, if it's fish, or else bash.
	Shell string
	// Attach is the session to attach to, or "" to start one.
	Attach string
}

// Run starts a session, or attaches to one, and relays it over stdin and
// stdout until either ends. It exits.
func Run(c Config) {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	if id := os.Getenv(sessionEnv); id != "" {
		os.Unsetenv(sessionEnv)
		runSession(id, c)
		return
	}
	id := c.Attach
	if id == "" {
		var err error
		if id, err = startSession(c); err != nil {
			log.Print(err)
			say(session.Error{Message: err.Error()})
			os.Exit(1)
		}
	}
	os.Exit(relay(id))
}

// say writes an update to stdout, for the app.
func say(u session.Update) {
	data, _ := session.Encode(u)
	os.Stdout.Write(append(data, '\n'))
}

// The server's own messages are of the session protocol's form, each a
// JSON object with its type, and no more. The first on a connection to a
// session's socket says what it's for: "attach", to be the client; "info",
// to be told what the session is doing (an Info); or "kill", to end it.
// "bye", from the app, says the client is going on purpose; and "detach",
// from the client, that it is, and to leave the session running.

// message is a message of the server's own, of type t.
func message(t string) string { return `{"type":"` + t + `"}` + "\n" }

// messageType is the type of a message.
func messageType(line []byte) string {
	var head struct{ Type string }
	json.Unmarshal(line, &head)
	return head.Type
}

// relay attaches to session id, and copies between it and stdin and
// stdout, until either ends. It returns the exit status.
func relay(id string) int {
	conn, err := dial(id)
	if err != nil {
		log.Printf("session %s: %v", id, err)
		say(session.Gone{Message: "The session has ended."})
		return 1
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, message("attach")); err != nil {
		say(session.Gone{Message: "The session has ended."})
		return 1
	}
	go func() {
		// The app's requests; the end of them, its going.
		io.Copy(conn, os.Stdin)
		conn.(*net.UnixConn).CloseWrite()
	}()
	io.Copy(os.Stdout, conn)
	return 0
}

// startSession starts a session in a process of its own, which outlives
// this one, and returns its ID once it's ready to attach to.
func startSession(c Config) (string, error) {
	dir, err := socketDir()
	if err != nil {
		return "", err
	}
	id := newID()
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	logFile, err := os.OpenFile(logPath(dir, id), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return "", err
	}
	defer logFile.Close()
	ready, readyW, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer ready.Close()
	args := []string{"server", "-dir=" + c.Dir}
	if c.Shell != "" {
		args = append(args, "-shell="+c.Shell)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), sessionEnv+"="+id)
	cmd.Dir = "/"
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.ExtraFiles = []*os.File{readyW}
	detach(cmd)
	err = cmd.Start()
	readyW.Close()
	if err != nil {
		return "", err
	}
	cmd.Process.Release()
	// It says "ready" once it's listening, or why it couldn't start.
	said, _ := io.ReadAll(io.LimitReader(ready, 4096))
	if msg := strings.TrimSpace(string(said)); msg != "ready" {
		if msg == "" {
			msg = "the session's process exited"
		}
		return "", errors.New(msg)
	}
	return id, nil
}

// sessionEnv names the session that a server started with it is to run.
const sessionEnv = "RAGGEDY_CONSOLE_SESSION"

// defaultShell is the user's shell if it's fish, which sessions can run as
// well as bash, and bash otherwise.
func defaultShell() string {
	if sh := os.Getenv("SHELL"); shell.IsFish(sh) {
		return sh
	}
	return "bash"
}

// helperCommand is this binary, which runs as the shell's pager and
// browser (by links), or "" to page with cat, and leave $BROWSER be, if
// it can't be found.
func helperCommand() string {
	exe, err := os.Executable()
	if err != nil {
		log.Println("paging with cat:", err)
		return ""
	}
	return exe
}

var errClosed = errors.New("the connection has closed")

// lines is a connection to a session's socket: its messages, a line
// each, as JSON.
type lines struct {
	in   chan []byte // closed at the end of input
	mu   sync.Mutex
	out  io.Writer
	done chan struct{}
	once sync.Once
}

func newLines(r io.Reader, w io.Writer) *lines {
	l := &lines{in: make(chan []byte), out: w, done: make(chan struct{})}
	go func() {
		defer close(l.in)
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadBytes('\n')
			if len(line) > 0 {
				select {
				case l.in <- line:
				case <-l.done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return l
}

// Read reads the client's next message, which an error ends.
func (l *lines) Read() ([]byte, error) {
	select {
	case line, ok := <-l.in:
		if !ok {
			return nil, io.EOF
		}
		return line, nil
	case <-l.done:
		return nil, errClosed
	}
}

// Write sends the client an update.
func (l *lines) Write(u session.Update) error {
	data, err := session.Encode(u)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.out.Write(append(data, '\n'))
	return err
}

// Close ends the connection's input.
func (l *lines) Close() { l.once.Do(func() { close(l.done) }) }
