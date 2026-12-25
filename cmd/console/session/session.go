// Package session is a session: a shell, run for the console's web clients,
// and what each of their requests does to it. A client and the
// session speak the session protocol (package protocol, mirrored in
// web/src/protocol.d.ts); the server (see package server) carries it.
package session

import (
	"errors"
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

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

// A Session is a shell, run for its clients (see attach.go): it does what
// their requests say, and sends them updates. How they reach each other is
// the server's (see package server).
type Session struct {
	shell *shell.Session
	id    string        // the session's, as hello says
	name  string        // the shell's, as hello says
	done  chan struct{} // closed once the shell has exited

	// mu guards what follows, and orders the updates sent.
	mu         sync.Mutex
	hello      *protocol.Hello // once the shell has started, with its folder now
	commands   []*command
	shellCells int // how many of the shell's own output, but the last command's
	clients    map[Client]*view
	active     Client // one of them, or nil
	cols       uint16 // the terminal's
	rows       uint16
	timer      *time.Timer
	delay      time.Duration // until changes are sent

	// What's shown of the shell's state: from its variables, and the repo
	// it's in; and what was last sent of it.
	vars       map[string]string
	canBack    bool // it has folders to go back to
	canForward bool
	repo       repo
	ran        map[string]string // by statuses' commands (run.go)
	cancelRuns func()            // stops those running
	statusSent *protocol.Status
}

// Start starts a session's shell; id is the session's, which hello says.
// Its updates go to clients once they join.
func Start(id string, opts shell.Options) (*Session, error) {
	opts.Vars = statusVars()
	sh, err := shell.Start(opts)
	if err != nil {
		return nil, err
	}
	s := &Session{shell: sh, id: id, name: filepath.Base(opts.Shell), done: make(chan struct{}),
		clients: map[Client]*view{}, cols: 80, rows: 24, delay: flushDelay}
	go editorName() // for when the shell is ready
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
		if e, ok := e.(shell.Closed); ok {
			log.Printf("the shell exited (%d)", e.Code)
			close(s.done)
			return
		}
	}
}

// event sends what an event changes. Output is rendered into lines, sent
// later; other updates go now, after them.
func (s *Session) event(e shell.Event) {
	switch e := e.(type) {
	case shell.Output:
		s.write(e.ID, e.Stream, e.Data)
		return
	case shell.Vars:
		s.vars, s.canBack, s.canForward = e.Vars, e.Back, e.Forward
		s.status()
		return
	case shell.Ready:
		s.in(e.Dir)
	case shell.Exit:
		s.in(e.Dir)
	case shell.Dir:
		s.in(e.Dir)
	}
	c := s.command(e.Command())
	if c != nil {
		c.event(e)
	}
	s.flush()
	u := s.toUpdate(e)
	s.emit(u)
	switch u := u.(type) {
	case protocol.Hello:
		s.hello = &u
		s.status()
	case protocol.Mode, protocol.Keys, protocol.Job, protocol.Pager:
		if c != nil {
			c.keep(u)
		}
	case protocol.Screen:
		if c != nil {
			c.keep(u)
			if u.Alternate {
				s.emit(c.setsModes())
			}
		}
	}
}

// in follows the shell to dir, or that it's still there: each time, as a
// command may have switched branches. The status goes before the update that
// says so, so the client knows the repo with the folder; but after hello.
func (s *Session) in(dir string) {
	if dir == "" {
		return
	}
	s.repo = findRepo(dir)
	s.runStatuses(dir)
	if s.hello != nil {
		s.hello.Dir = dir
		s.status()
	}
}

// status sends what's shown of the shell's state, if it changed.
func (s *Session) status() {
	u := protocol.Status{Status: shown(s.vars, s.repo, s.ran), Root: s.repo.root, Back: s.canBack, Forward: s.canForward}
	if s.statusSent != nil && reflect.DeepEqual(u, *s.statusSent) {
		return
	}
	s.statusSent = &u
	s.emit(u)
}

// Done is closed once the session's shell has exited, and its clients been
// sent closed.
func (s *Session) Done() <-chan struct{} { return s.done }

// Close ends the session, and its shell.
func (s *Session) Close() { s.shell.Close() }

// Handle does what a request from client c says. Some are answered at once,
// from what's kept, or the machine's files, or by an error or an empty
// answer; others, by the shell's updates later, which all clients are sent.
// To use the shell makes c the active client.
func (s *Session) Handle(c Client, req protocol.Request) {
	sess, send := s.shell, func(u protocol.Update) { s.reply(c, u) }
	switch req.(type) {
	case *protocol.Run, *protocol.Input, *protocol.Interrupt, *protocol.Suspend, *protocol.Stop, *protocol.EOF, *protocol.Move, *protocol.Complete, *protocol.Suggest:
		s.mu.Lock()
		if s.active != c {
			s.activate(c)
		}
		s.mu.Unlock()
	}
	switch r := req.(type) {
	case *protocol.Run:
		if !s.started(c, r.ID, r.Command) {
			break
		}
		if err := sess.Run(r.ID, r.Command); err != nil {
			s.mu.Lock()
			s.command(r.ID).exit(-1)
			s.emit(protocol.Error{ID: r.ID, Message: err.Error()})
			s.mu.Unlock()
		}
	case *protocol.Input:
		// Input that arrives just after its command ended is dropped.
		if err := sess.Input(r.ID, r.Data); err != nil && err != shell.ErrNotRunning {
			send(protocol.Error{Message: err.Error()})
		}
	case *protocol.Interrupt:
		sess.Interrupt(r.ID)
	case *protocol.Suspend:
		sess.Suspend(r.ID)
	case *protocol.Stop:
		sess.Stop(r.ID)
	case *protocol.AskHistory:
		if r.ID != 0 {
			if err := sess.ProgramHistory(r.ID); err != nil && err != shell.ErrNotRunning {
				send(protocol.Error{Message: "history: " + err.Error()})
			}
			break
		}
		if err := sess.History(); err != nil {
			send(protocol.Error{Message: "history: " + err.Error()})
		}
	case *protocol.Complete:
		// Always answer, so the client isn't left waiting.
		if err := sess.Complete(r.Req, r.ID, r.Command); err != nil {
			send(protocol.Completions{Answers: protocol.Answers{Req: r.Req}})
		}
	case *protocol.Suggest:
		if err := sess.Suggest(r.Req, r.Command); err != nil {
			send(protocol.Suggestion{Answers: protocol.Answers{Req: r.Req}})
		}
	case *protocol.EOF:
		if err := sess.EOF(); err != nil {
			send(protocol.Error{Message: "eof: " + err.Error()})
		}
	case *protocol.Move:
		// Answered, moved or not, unless a command runs.
		var err error
		if r.Action == "to" {
			var dir string
			if dir, err = s.folder(r.Dir); err == nil {
				err = sess.GoTo(dir)
			}
		} else {
			err = sess.Move(r.Action == "prev")
		}
		if err != nil && err != shell.ErrBusy {
			send(protocol.Error{Message: err.Error()})
		}
	case *protocol.AskFolders:
		go func() {
			send(protocol.Folders{Answers: protocol.Answers{Req: r.Req}, Folders: folders(s.from(), r.Path)})
		}()
	case *protocol.AskVariables:
		// The client asks again after a command.
		if err := sess.Variables(); err != nil && err != shell.ErrBusy {
			send(protocol.Error{Message: "variables: " + err.Error()})
		}
	case *protocol.PagerAction:
		switch r.Action {
		case "more":
			sess.PagerMore(r.ID, r.Lines)
		case "search":
			sess.PagerSearch(r.ID, r.Query)
		case "close":
			sess.PagerClose(r.ID)
		default:
			send(protocol.Error{Message: "unknown pager action " + strconv.Quote(r.Action)})
		}
	case *protocol.Open:
		// In the background: the application may take a while to start.
		go func() {
			err := openFile(*r)
			if p, ok := errors.AsType[*programError](err); ok {
				send(protocol.Program{URI: r.URI, Path: p.path})
			} else if err != nil {
				send(protocol.Error{Message: err.Error()})
			}
		}()
	case *protocol.Read:
		go func() {
			text, err := readFile(r.URI)
			u := protocol.File{Answers: protocol.Answers{Req: r.Req}, Data: text}
			if err != nil {
				u.Message = err.Error()
			}
			send(u)
		}()
	case *protocol.Resize:
		s.look(c, func(v *view) { v.cols, v.rows = r.Cols, r.Rows })
	case *protocol.AskLines:
		s.mu.Lock()
		defer s.mu.Unlock()
		if lines, ok := s.lineRange(r.CellOf, r.From, r.To); ok {
			c.Write(protocol.Range{Answers: protocol.Answers{Req: r.Req}, Content: lines})
		} else {
			c.Write(protocol.Range{Answers: protocol.Answers{Req: r.Req}, Message: "These lines are no longer kept."})
		}
	case *protocol.Find:
		s.mu.Lock()
		defer s.mu.Unlock()
		c.Write(protocol.FoundIn{Answers: protocol.Answers{Req: r.Req}, Found: s.find(r.Query)})
	case *protocol.Colors:
		if !shell.ValidColor(r.Fg) || !shell.ValidColor(r.Bg) {
			send(protocol.Error{Message: "colors are #rrggbb"})
			return
		}
		s.look(c, func(v *view) { v.colors = &shell.Colors{Fg: r.Fg, Bg: r.Bg} })
	default:
		send(protocol.Error{Message: fmt.Sprintf("unknown request %T", req)})
	}
}

// reply sends a client an update now.
func (s *Session) reply(c Client, u protocol.Update) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.Write(u)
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

// toUpdate is what clients are told of an event. Most updates have its very
// fields.
func (s *Session) toUpdate(e shell.Event) protocol.Update {
	switch e := e.(type) {
	case shell.Ready:
		home, _ := os.UserHomeDir()
		return protocol.Hello{Version: protocol.Version, Session: s.id, Shell: s.name, Dir: e.Dir, Home: home, Host: remoteHost(), Desktop: hasDesktop(), Editor: editorName(), Scripts: scripts()}
	case shell.Exit:
		return protocol.Exit(e)
	case shell.Mode:
		return protocol.Mode(e)
	case shell.Screen:
		return protocol.Screen(e)
	case shell.Keys:
		return protocol.Keys(e)
	case shell.Job:
		return protocol.Job(e)
	case shell.History:
		return protocol.History(e)
	case shell.Completions:
		return protocol.Completions{Answers: protocol.Answers{Req: e.Req}, Word: e.Word, Items: e.Items}
	case shell.Suggestion:
		return protocol.Suggestion{Answers: protocol.Answers{Req: e.Req}, Data: e.Line}
	case shell.Pager:
		return protocol.Pager(e)
	case shell.Dir:
		return protocol.Dir(e)
	case shell.Variables:
		return protocol.Variables(e)
	case shell.Browse:
		return protocol.Browse(e)
	case shell.Closed:
		return protocol.Closed(e)
	case shell.Stuck:
		msg := stuckMessage(s.name, e.Wrote)
		log.Print(msg)
		return protocol.Error{Message: msg}
	}
	return protocol.Error{Message: fmt.Sprintf("unknown event %T", e)}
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
