// Package session is a session: a shell, run for the console's web client,
// and what each of the client's requests does to it. The client and the
// session speak the session protocol (protocol.go, mirrored in
// web/src/protocol.d.ts) over a Conn, which the server (see package server)
// provides.
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/raggedy/console/internal/shell"
)

// A Conn carries a session's messages to and from its client.
type Conn interface {
	// Read reads the client's next request. A *json.SyntaxError is for
	// one that wasn't JSON; any other error ends the session.
	Read(*Request) error
	Write(Update) error
	// Close ends the session's input, once its shell has exited.
	Close()
}

// A Session is a shell, run for a client.
type Session struct {
	shell *shell.Session
	name  string // the shell's, as hello says
}

// Start starts a session's shell.
func Start(opts shell.Options) (*Session, error) {
	sh, err := shell.Start(opts)
	if err != nil {
		return nil, err
	}
	return &Session{shell: sh, name: filepath.Base(opts.Shell)}, nil
}

// Close ends the session, and its shell.
func (s *Session) Close() { s.shell.Close() }

// Serve serves the session to a client over t, until the shell exits or
// t's input ends.
//
// TODO: sessions should outlive connections, so that reloading the page or
// opening a second window reattaches instead of starting a new shell: a
// per-user server would keep them, and serve each to a client at a time.
func (s *Session) Serve(t Conn) {
	sess := s.shell
	send := t.Write

	// Forward session events. Keep draining after errors so the session
	// can always deliver its final Closed event.
	go func() {
		ok := true
		for e := range sess.Events() {
			if ok {
				ok = send(s.toUpdate(e)) == nil
			}
			if e.Kind == shell.Closed {
				log.Printf("the shell exited (%d)", e.Code)
				t.Close()
				return
			}
		}
	}()

	for {
		var req Request
		if err := t.Read(&req); err != nil {
			var syntaxErr *json.SyntaxError
			if errors.As(err, &syntaxErr) {
				send(Update{Type: "error", Message: "malformed request"})
				continue
			}
			return
		}
		switch req.Type {
		case "run":
			if err := sess.Run(req.ID, req.Command); err != nil {
				send(Update{Type: "error", ID: ptr(req.ID), Message: err.Error()})
			}
		case "input":
			// Input that arrives just after its command ended is dropped.
			if err := sess.Input(req.ID, req.Data); err != nil && err != shell.ErrNotRunning {
				send(Update{Type: "error", Message: err.Error()})
			}
		case "interrupt":
			sess.Interrupt(req.ID)
		case "stop":
			sess.Stop(req.ID)
		case "history":
			if req.In != 0 {
				if err := sess.ProgramHistory(req.In); err != nil && err != shell.ErrNotRunning {
					send(Update{Type: "error", Message: "history: " + err.Error()})
				}
				break
			}
			if err := sess.History(); err != nil {
				send(Update{Type: "error", Message: "history: " + err.Error()})
			}
		case "complete":
			// Always answer, so the client isn't left waiting.
			if err := sess.Complete(req.ID, req.In, req.Command); err != nil {
				send(Update{Type: "completions", ID: ptr(req.ID), Items: []shell.Completion{}})
			}
		case "suggest":
			if err := sess.Suggest(req.ID, req.Command); err != nil {
				send(Update{Type: "suggestion", ID: ptr(req.ID)})
			}
		case "eof":
			if err := sess.EOF(); err != nil {
				send(Update{Type: "error", Message: "eof: " + err.Error()})
			}
		case "dir":
			// Answered, moved or not, unless a command runs.
			if err := sess.Move(req.Action == "prev"); err != nil && err != shell.ErrBusy {
				send(Update{Type: "error", Message: "dir: " + err.Error()})
			}
		case "pager":
			switch req.Action {
			case "more":
				sess.PagerMore(req.ID, req.Lines)
			case "search":
				sess.PagerSearch(req.ID, req.Query)
			case "close":
				sess.PagerClose(req.ID)
			default:
				send(Update{Type: "error", Message: "unknown pager action " + strconv.Quote(req.Action)})
			}
		case "open":
			// In the background: the application may take a while to start.
			go func() {
				if err := openFile(req.URI); err != nil {
					send(Update{Type: "error", Message: err.Error()})
				}
			}()
		case "resize":
			if err := sess.Resize(req.Cols, req.Rows); err != nil {
				send(Update{Type: "error", Message: err.Error()})
			}
		default:
			send(Update{Type: "error", Message: "unknown request type " + strconv.Quote(req.Type)})
		}
	}
}

func (s *Session) toUpdate(e shell.Event) Update {
	switch e.Kind {
	case shell.Ready:
		return Update{Type: "hello", Version: Version, Shell: s.name, Dir: e.Dir}
	case shell.Output:
		return Update{Type: "output", ID: ptr(e.ID), Stream: e.Stream, Data: e.Data}
	case shell.Exit:
		return Update{Type: "exit", ID: ptr(e.ID), Code: ptr(e.Code), Dir: e.Dir}
	case shell.Mode:
		return Update{Type: "mode", ID: ptr(e.ID), Echo: ptr(e.Echo), Canonical: ptr(e.Canonical), LineEditor: ptr(e.LineEditor)}
	case shell.Screen:
		return Update{Type: "screen", ID: ptr(e.ID), Alternate: ptr(e.Alternate)}
	case shell.Job:
		return Update{Type: "job", ID: ptr(e.ID), Pgid: ptr(e.Pgid), Name: e.Name}
	case shell.History:
		u := Update{Type: "history", Entries: e.Entries}
		if e.ID != 0 {
			u.ID = ptr(e.ID)
		}
		return u
	case shell.Completions:
		return Update{Type: "completions", ID: ptr(e.ID), Word: e.Word, Items: e.Items}
	case shell.Suggestion:
		return Update{Type: "suggestion", ID: ptr(e.ID), Data: e.Data}
	case shell.Pager:
		return Update{Type: "pager", ID: ptr(e.ID), State: e.State, Lines: ptr(e.Lines)}
	case shell.Dir:
		return Update{Type: "dir", Dir: e.Dir}
	case shell.Closed:
		return Update{Type: "closed", Code: ptr(e.Code)}
	case shell.Stuck:
		msg := stuckMessage(s.name, e.Data)
		log.Print(msg)
		return Update{Type: "error", Message: msg}
	}
	return Update{Type: "error", Message: fmt.Sprintf("unknown event %d", e.Kind)}
}

// escapes matches terminal escape sequences, as fish writes around its prompt.
var escapes = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)|[ -/]*[0-~])`)

// stuckMessage says a shell hasn't started, with the last lines it wrote to
// its terminal, which may say why.
func stuckMessage(name, early string) string {
	msg := fmt.Sprintf("%s hasn't started after %s", name, shell.StartTimeout)
	text := strings.ReplaceAll(escapes.ReplaceAllString(early, ""), "\r", "")
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	if len(lines) == 0 {
		return msg + ", and has written nothing. Something in its startup files may be waiting."
	}
	return msg + ". It last wrote: " + strings.Join(lines, " / ")
}
