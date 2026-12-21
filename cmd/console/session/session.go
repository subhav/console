// Package session is a session: a shell, run for the console's web client,
// and what each of the client's requests does to it. The client and the
// session speak the session protocol (protocol.go, mirrored in
// web/src/protocol.d.ts) over a Conn, which the server (see package server)
// provides.
package session

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/raggedy/console/internal/shell"
)

// A Session is a shell, run for a client: it does what the client's
// requests say, and sends the client updates. How they reach each other is
// the server's (see package server).
type Session struct {
	shell *shell.Session
	id    string        // the session's, as hello says
	name  string        // the shell's, as hello says
	done  chan struct{} // closed once the shell has exited

	// mu guards commands' output (see output.go), and orders the updates
	// sent from it.
	mu      sync.Mutex
	send    func(Update) error // to the client attached (see attach.go)
	ok      bool               // a client is attached, and no send to it has failed
	outputs map[int]*output
	order   []int // of outputs, oldest first
	rows    int   // the terminal's
	timer   *time.Timer
	delay   time.Duration // until changes are sent
	flooded bool          // lines came faster than they were sent

	// What's shown of the shell's state: from its variables, and the repo
	// it's in; and what was last sent of it.
	vars       map[string]string
	repo       repo
	ran        map[string]string // by statuses' commands (run.go)
	cancelRuns func()            // stops those running
	statusSent *Update

	// What a client that attaches is told (see attach.go).
	hello   *Update // once the shell has started, with its folder now
	records []*record
	seq     int
	redraw  bool // a program on the full screen is to draw it again
}

// Start starts a session's shell; id is the session's, which hello says.
// Its updates go to a client once one attaches.
func Start(id string, opts shell.Options) (*Session, error) {
	opts.Vars = statusVars()
	sh, err := shell.Start(opts)
	if err != nil {
		return nil, err
	}
	s := &Session{shell: sh, id: id, name: filepath.Base(opts.Shell), done: make(chan struct{}),
		outputs: map[int]*output{}, rows: 24, delay: flushDelay}
	go s.forward()
	return s, nil
}

// forward sends the shell's events as updates. It keeps draining them
// after a failed send, so the shell can always deliver its last, Closed.
func (s *Session) forward() {
	for e := range s.shell.Events() {
		s.mu.Lock()
		s.event(e)
		s.mu.Unlock()
		if e.Kind == shell.Closed {
			log.Printf("the shell exited (%d)", e.Code)
			close(s.done)
			return
		}
	}
}

// event sends what an event changes. Output is rendered into lines, sent
// later; other updates go now, after them.
func (s *Session) event(e shell.Event) {
	if e.Kind == shell.Output {
		s.write(e.ID, e.Stream, e.Data)
		return
	}
	switch e.Kind {
	case shell.Vars:
		s.vars = e.Vars
		s.status()
		return
	case shell.Ready, shell.Exit, shell.Dir:
		// Each time: a command may have switched branches. Sent before the
		// update, so the client knows the repo with the folder; but hello
		// goes first.
		if e.Dir != "" {
			s.repo = findRepo(e.Dir)
			s.runStatuses(e.Dir)
			if e.Kind != shell.Ready {
				s.status()
			}
		}
	}
	switch e.Kind {
	case shell.Screen:
		if o := s.output(e.ID); e.Alternate && !o.alt {
			s.closeCell(e.ID, o, false)
			o.alt = true
		} else {
			o.alt = e.Alternate
		}
	case shell.Mode:
		s.setInteractive(e.ID, !e.Canonical && !e.LineEditor && !e.Echo)
	case shell.Exit:
		o := s.output(e.ID)
		o.done = true
		if !o.paging {
			s.end(e.ID, o)
		}
	case shell.Pager:
		// Paged output is read as far as asked, which may go on after the
		// command exits.
		o := s.output(e.ID)
		switch e.State {
		case "open":
			o.paging = true
		case "end", "closed":
			o.paging = false
			if o.done {
				s.end(e.ID, o)
			}
		}
	}
	s.flush()
	u := s.toUpdate(e)
	s.emit(u)
	s.keep(u)
	if e.Kind == shell.Ready {
		s.status()
	}
}

// status sends what's shown of the shell's state, if it changed.
func (s *Session) status() {
	u := Update{Type: "status", Status: shown(s.vars, s.repo, s.ran), Root: s.repo.root}
	if s.statusSent != nil && reflect.DeepEqual(u, *s.statusSent) {
		return
	}
	s.statusSent = &u
	s.emit(u)
}

// Done is closed once the session's shell has exited, and the client been
// sent closed.
func (s *Session) Done() <-chan struct{} { return s.done }

// Close ends the session, and its shell.
func (s *Session) Close() { s.shell.Close() }

// Handle does what a request from the client says. Some requests are
// answered at once, by an error or an empty answer; others, by the shell's
// updates later.
func (s *Session) Handle(req Request) {
	sess, send := s.shell, s.reply
	switch req.Type {
	case "run":
		// The shell's output before it is over.
		s.mu.Lock()
		s.closeCell(0, s.output(0), false)
		s.started(req.ID, req.Command)
		s.mu.Unlock()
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
		if req.ID != 0 {
			if err := sess.ProgramHistory(req.ID); err != nil && err != shell.ErrNotRunning {
				send(Update{Type: "error", Message: "history: " + err.Error()})
			}
			break
		}
		if err := sess.History(); err != nil {
			send(Update{Type: "error", Message: "history: " + err.Error()})
		}
	case "complete":
		// Always answer, so the client isn't left waiting.
		if err := sess.Complete(req.Req, req.ID, req.Command); err != nil {
			send(Update{Type: "completions", Req: ptr(req.Req), Items: []shell.Completion{}})
		}
	case "suggest":
		if err := sess.Suggest(req.Req, req.Command); err != nil {
			send(Update{Type: "suggestion", Req: ptr(req.Req)})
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
	case "read":
		go func() {
			text, err := readFile(req.URI)
			u := Update{Type: "file", Req: ptr(req.Req), Data: text}
			if err != nil {
				u.Message = err.Error()
			}
			send(u)
		}()
	case "resize":
		s.mu.Lock()
		s.rows = max(1, int(req.Rows))
		redraw := s.redraw && s.fullScreen()
		s.redraw = false
		s.mu.Unlock()
		if redraw {
			// The size changes, briefly, for the program on the full
			// screen to draw it again, for a client that attached.
			sess.Resize(req.Cols, req.Rows+1)
		}
		if err := sess.Resize(req.Cols, req.Rows); err != nil {
			send(Update{Type: "error", Message: err.Error()})
		}
	case "lines":
		s.mu.Lock()
		defer s.mu.Unlock()
		if lines, ok := s.lineRange(req.ID, req.Cell, req.From, req.To); ok {
			s.emit(Update{Type: "range", Req: ptr(req.Req), Content: lines})
		} else {
			s.emit(Update{Type: "range", Req: ptr(req.Req), Message: "These lines are no longer kept."})
		}
	case "find":
		s.mu.Lock()
		defer s.mu.Unlock()
		s.emit(Update{Type: "found", Req: ptr(req.Req), Found: s.find(req.Query)})
	case "colors":
		if !shell.ValidColor(req.Fg) || !shell.ValidColor(req.Bg) {
			send(Update{Type: "error", Message: "colors are #rrggbb"})
			return
		}
		sess.SetColors(shell.Colors{Fg: req.Fg, Bg: req.Bg})
	default:
		send(Update{Type: "error", Message: "unknown request type " + strconv.Quote(req.Type)})
	}
}

// reply sends the client an update now.
func (s *Session) reply(u Update) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(u)
	return nil
}

// remoteHost is this machine's name, if the user is at another, here over
// ssh; or "" if they're at this one.
func remoteHost() string {
	if os.Getenv("SSH_CONNECTION") == "" {
		return ""
	}
	name, _ := os.Hostname()
	name, _, _ = strings.Cut(name, ".")
	return name
}

func (s *Session) toUpdate(e shell.Event) Update {
	switch e.Kind {
	case shell.Ready:
		home, _ := os.UserHomeDir()
		return Update{Type: "hello", Version: Version, Session: s.id, Shell: s.name, Dir: e.Dir, Home: home, Host: remoteHost(), Desktop: hasDesktop()}
	case shell.Exit:
		return Update{Type: "exit", ID: ptr(e.ID), Code: ptr(e.Code), Dir: e.Dir}
	case shell.Mode:
		return Update{Type: "mode", ID: ptr(e.ID), Echo: ptr(e.Echo), Canonical: ptr(e.Canonical), LineEditor: ptr(e.LineEditor)}
	case shell.Screen:
		return Update{Type: "screen", ID: ptr(e.ID), Alternate: ptr(e.Alternate)}
	case shell.Keys:
		return Update{Type: "keys", ID: ptr(e.ID), AppCursor: ptr(e.KeyModes.AppCursor), BracketedPaste: ptr(e.KeyModes.BracketedPaste)}
	case shell.Job:
		return Update{Type: "job", ID: ptr(e.ID), Pgid: ptr(e.Pgid), Name: e.Name}
	case shell.History:
		u := Update{Type: "history", Entries: e.Entries}
		if e.ID != 0 {
			u.ID = ptr(e.ID)
		}
		return u
	case shell.Completions:
		return Update{Type: "completions", Req: ptr(e.Req), Word: e.Word, Items: e.Items}
	case shell.Suggestion:
		return Update{Type: "suggestion", Req: ptr(e.Req), Data: e.Data}
	case shell.Pager:
		return Update{Type: "pager", ID: ptr(e.ID), State: e.State, Lines: ptr(e.Lines)}
	case shell.Dir:
		return Update{Type: "dir", Dir: e.Dir}
	case shell.Browse:
		return Update{Type: "browse", ID: ptr(e.ID), URL: e.Data}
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
