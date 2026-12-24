// Package session is a session: a shell, run for the console's web clients,
// and what each of their requests does to it. A client and the
// session speak the session protocol (protocol.go, mirrored in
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

	// mu guards commands' output (see output.go), and orders the updates
	// sent from it.
	mu      sync.Mutex
	clients map[Client]*view
	active  Client // one of them, or nil
	outputs map[int]*output
	order   []int  // of outputs, oldest first
	cols    uint16 // the terminal's
	rows    uint16
	timer   *time.Timer
	delay   time.Duration // until changes are sent
	flooded bool          // more came than is to be sent at once, or often

	// What's shown of the shell's state: from its variables, and the repo
	// it's in; and what was last sent of it.
	vars       map[string]string
	canBack    bool // it has folders to go back to
	canForward bool
	repo       repo
	ran        map[string]string // by statuses' commands (run.go)
	cancelRuns func()            // stops those running
	statusSent *Status

	// What a client that attaches is told (see attach.go).
	hello   *Hello // once the shell has started, with its folder now
	records []*record
	seq     int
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
		clients: map[Client]*view{}, outputs: map[int]*output{}, cols: 80, rows: 24, delay: flushDelay}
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
		s.vars, s.canBack, s.canForward = e.Vars, e.Back, e.Forward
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
	switch {
	case e.Kind == shell.Ready:
		s.status()
	case e.Kind == shell.Screen && e.Alternate:
		s.emitModes(e.ID)
	}
}

// status sends what's shown of the shell's state, if it changed.
func (s *Session) status() {
	u := Status{Status: shown(s.vars, s.repo, s.ran), Root: s.repo.root, Back: s.canBack, Forward: s.canForward}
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
func (s *Session) Handle(c Client, req Request) {
	sess, send := s.shell, func(u Update) { s.reply(c, u) }
	switch req.(type) {
	case *Run, *Input, *Interrupt, *Suspend, *Stop, *EOF, *Move, *Complete, *Suggest:
		s.mu.Lock()
		if s.active != c {
			s.activate(c)
		}
		s.mu.Unlock()
	}
	switch r := req.(type) {
	case *Run:
		if !s.started(c, r.ID, r.Command) {
			break
		}
		if err := sess.Run(r.ID, r.Command); err != nil {
			s.mu.Lock()
			u := Error{ID: r.ID, Message: err.Error()}
			s.emit(u)
			s.keep(u)
			s.mu.Unlock()
		}
	case *Input:
		// Input that arrives just after its command ended is dropped.
		if err := sess.Input(r.ID, r.Data); err != nil && err != shell.ErrNotRunning {
			send(Error{Message: err.Error()})
		}
	case *Interrupt:
		sess.Interrupt(r.ID)
	case *Suspend:
		sess.Suspend(r.ID)
	case *Stop:
		sess.Stop(r.ID)
	case *AskHistory:
		if r.ID != 0 {
			if err := sess.ProgramHistory(r.ID); err != nil && err != shell.ErrNotRunning {
				send(Error{Message: "history: " + err.Error()})
			}
			break
		}
		if err := sess.History(); err != nil {
			send(Error{Message: "history: " + err.Error()})
		}
	case *Complete:
		// Always answer, so the client isn't left waiting.
		if err := sess.Complete(r.Req, r.ID, r.Command); err != nil {
			send(Completions{Answers: Answers{r.Req}})
		}
	case *Suggest:
		if err := sess.Suggest(r.Req, r.Command); err != nil {
			send(Suggestion{Answers: Answers{r.Req}})
		}
	case *EOF:
		if err := sess.EOF(); err != nil {
			send(Error{Message: "eof: " + err.Error()})
		}
	case *Move:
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
			send(Error{Message: err.Error()})
		}
	case *AskFolders:
		go func() { send(Folders{Answers: Answers{r.Req}, Folders: folders(s.dir(), r.Path)}) }()
	case *AskVariables:
		// The client asks again after a command.
		if err := sess.Variables(); err != nil && err != shell.ErrBusy {
			send(Error{Message: "variables: " + err.Error()})
		}
	case *PagerAction:
		switch r.Action {
		case "more":
			sess.PagerMore(r.ID, r.Lines)
		case "search":
			sess.PagerSearch(r.ID, r.Query)
		case "close":
			sess.PagerClose(r.ID)
		default:
			send(Error{Message: "unknown pager action " + strconv.Quote(r.Action)})
		}
	case *Open:
		// In the background: the application may take a while to start.
		go func() {
			err := openFile(*r)
			if p, ok := errors.AsType[*programError](err); ok {
				send(Program{URI: r.URI, Path: p.path})
			} else if err != nil {
				send(Error{Message: err.Error()})
			}
		}()
	case *Read:
		go func() {
			text, err := readFile(r.URI)
			u := File{Answers: Answers{r.Req}, Data: text}
			if err != nil {
				u.Message = err.Error()
			}
			send(u)
		}()
	case *Resize:
		s.look(c, func(v *view) { v.cols, v.rows = r.Cols, r.Rows })
	case *AskLines:
		s.mu.Lock()
		defer s.mu.Unlock()
		if lines, ok := s.lineRange(r.ID, r.Cell, r.From, r.To); ok {
			c.Write(Range{Answers: Answers{r.Req}, Content: lines})
		} else {
			c.Write(Range{Answers: Answers{r.Req}, Message: "These lines are no longer kept."})
		}
	case *Find:
		s.mu.Lock()
		defer s.mu.Unlock()
		c.Write(FoundIn{Answers: Answers{r.Req}, Found: s.find(r.Query)})
	case *Colors:
		if !shell.ValidColor(r.Fg) || !shell.ValidColor(r.Bg) {
			send(Error{Message: "colors are #rrggbb"})
			return
		}
		s.look(c, func(v *view) { v.colors = &shell.Colors{Fg: r.Fg, Bg: r.Bg} })
	default:
		send(Error{Message: fmt.Sprintf("unknown request %T", req)})
	}
}

// reply sends a client an update now.
func (s *Session) reply(c Client, u Update) {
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

func (s *Session) toUpdate(e shell.Event) Update {
	switch e.Kind {
	case shell.Ready:
		home, _ := os.UserHomeDir()
		return Hello{Version: Version, Session: s.id, Shell: s.name, Dir: e.Dir, Home: home, Host: remoteHost(), Desktop: hasDesktop(), Editor: editorName(), Scripts: scripts()}
	case shell.Exit:
		return Exit{ID: e.ID, Code: e.Code, Dir: e.Dir, Unread: e.Data}
	case shell.Mode:
		return Mode{ID: e.ID, Echo: e.Echo, Canonical: e.Canonical, LineEditor: e.LineEditor, Waiting: e.Waiting}
	case shell.Screen:
		return Screen{ID: e.ID, Alternate: e.Alternate}
	case shell.Keys:
		return Keys{ID: e.ID, AppCursor: e.KeyModes.AppCursor, BracketedPaste: e.KeyModes.BracketedPaste}
	case shell.Job:
		return Job{ID: e.ID, Pgid: e.Pgid, Name: e.Name}
	case shell.History:
		return History{ID: e.ID, Entries: e.Entries}
	case shell.Completions:
		return Completions{Answers: Answers{e.Req}, Word: e.Word, Items: e.Items}
	case shell.Suggestion:
		return Suggestion{Answers: Answers{e.Req}, Data: e.Data}
	case shell.Pager:
		return Pager{ID: e.ID, State: e.State, Lines: e.Lines}
	case shell.Dir:
		return Dir{Dir: e.Dir}
	case shell.Variables:
		return Variables{Variables: e.Variables}
	case shell.Browse:
		return Browse{ID: e.ID, URL: e.Data}
	case shell.Closed:
		return Closed{Code: e.Code}
	case shell.Stuck:
		msg := stuckMessage(s.name, e.Data)
		log.Print(msg)
		return Error{Message: msg}
	}
	return Error{Message: fmt.Sprintf("unknown event %d", e.Kind)}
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
