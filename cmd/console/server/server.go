// Package server is the console's server (console server): it runs
// sessions (see package session), here or on another machine, each in a
// process of its own, which outlives the connections to it. Run starts one,
// or attaches to one already running, and relays it over stdin and stdout, a
// JSON message per line: for a client with one session. The app (see package
// app) has many, over one connection to Mux.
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
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

// Config says how to run shells, and which session to attach to.
type Config struct {
	// Dir is where shells start.
	Dir string
	// Shell is the shell to run: bash, zsh, fish, osh, ysh or sh, or a path to
	// one; "" for defaultShell.
	Shell string
	// Attach is the session to attach to, or "" to start one.
	Attach string
	// Private is for a session that's its client's alone, as an editor's: the
	// app doesn't list it, and it ends soon after its client goes, however
	// that was. It is until a client says to keep it, or detaches.
	Private bool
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
			say(os.Stdout, protocol.Error{Message: err.Error()})
			os.Exit(1)
		}
	}
	os.Exit(relay(id, os.Stdin, os.Stdout))
}

// say writes an update to out, for the app.
func say(out io.Writer, u protocol.Update) {
	data, _ := protocol.Encode(u)
	out.Write(append(data, '\n'))
}

// The server's own messages are of the session protocol's form, each a
// JSON object with its type, and no more. The first on a connection to a
// session's socket says what it's for: "attach", to be a client; "info",
// to be told what the session is doing (an Info); or "kill", to end it.
// "bye", from the app, says the client is going on purpose; and "detach",
// from the client, that it is, and to leave the session running. "private"
// and "keep", from an editor's extension, make the session private, or not
// (see Config); it answers with the same. A client of a private one is told so,
// by "private", as it attaches.

// message is a message of the server's own, of type t.
func message(t string) string { return `{"type":"` + t + `"}` + "\n" }

// messageType is the type of a message.
func messageType(line []byte) string {
	var head struct{ Type string }
	json.Unmarshal(line, &head)
	return head.Type
}

// relay attaches to session id, and copies between it and in and out, until
// either ends. It returns an exit status.
func relay(id string, in io.Reader, out io.Writer) int {
	conn, err := dial(id)
	if err != nil {
		log.Printf("session %s: %v", id, err)
		say(out, protocol.Gone{Message: "The session has ended."})
		return 1
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, message("attach")); err != nil {
		say(out, protocol.Gone{Message: "The session has ended."})
		return 1
	}
	go func() {
		// The app's requests; the end of them, its going.
		io.Copy(conn, in)
		conn.(*net.UnixConn).CloseWrite()
	}()
	io.Copy(out, conn)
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
	if c.Private {
		args = append(args, "-private")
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

// defaultShell is the user's shell if sessions can run it, and bash
// otherwise, or on a system without it, sh. Not sh if that's the user's shell
// and there's bash: it does more. On a Mac it's zsh in place of bash, whose own
// is 3.2: too old, and never to be newer.
func defaultShell() string {
	mac := runtime.GOOS == "darwin"
	if sh := os.Getenv("SHELL"); slices.Contains(shell.Kinds, shell.Kind(sh)) && !(mac && sh == "/bin/bash") {
		return sh
	}
	if mac {
		return "zsh"
	}
	if _, err := exec.LookPath("bash"); err != nil {
		return "sh"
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

// A lineConn is a connection to a session's socket: its messages, a line
// each, as JSON.
type lineConn struct {
	in   chan []byte // closed at the end of input
	mu   sync.Mutex
	conn net.Conn
	done chan struct{}
	once sync.Once
}

func newLineConn(conn net.Conn) *lineConn {
	l := &lineConn{in: make(chan []byte), conn: conn, done: make(chan struct{})}
	go func() {
		defer close(l.in)
		br := bufio.NewReader(conn)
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
func (l *lineConn) Read() ([]byte, error) {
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

// sendTimeout is how long an update may take to go. The session waits for it,
// and so may the program whose output it is, so a client that reads nothing
// (its computer asleep, say) can't have it wait for good. It's sent all it
// missed if it attaches again.
var sendTimeout = 10 * time.Second

// Write sends the client an update. If it can't, the connection ends.
func (l *lineConn) Write(u protocol.Update) error {
	data, err := protocol.Encode(u)
	if err != nil {
		return err
	}
	return l.send(append(data, '\n'))
}

// send sends the client a message, a whole line.
func (l *lineConn) send(line []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.conn.SetWriteDeadline(time.Now().Add(sendTimeout))
	_, err := l.conn.Write(line)
	if err != nil {
		l.Close()
	}
	return err
}

// Close ends the connection.
func (l *lineConn) Close() {
	l.once.Do(func() { close(l.done) })
	l.conn.Close()
}
