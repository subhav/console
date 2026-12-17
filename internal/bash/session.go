// Package bash runs an interactive Bash as a headless session: commands go in
// over a control channel, and their stdout and stderr come back separately and
// attributed to the command that produced them.
package bash

import (
	"bufio"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/pager"
	"github.com/raggedy/console/internal/readline"
)

//go:embed server.bash
var serverScript string

// EventKind says which fields of an Event are set.
type EventKind int

const (
	// Ready: bash has started. Dir is set.
	Ready EventKind = iota
	// Output: ID (0 for output outside any command), Stream and Data are set.
	Output
	// Exit: command ID finished. Code and Dir are set.
	Exit
	// Mode: the pty's line discipline changed. Echo and Canonical are set.
	Mode
	// Closed: bash exited. Code is set. No events follow.
	Closed
	// Screen: the program running as command ID switched to or from the
	// alternate screen, as full-screen programs do. Alternate is set. It
	// follows the Output that includes the switch.
	Screen
	// Job: the terminal's foreground process group changed while command ID
	// runs. Pgid and Name are set; Pgid is 0 when bash itself is in the
	// foreground, running a builtin, function or loop. Bash gives each
	// pipeline its own group, so a command can go through several. It's
	// polled, so short-lived groups may never be reported.
	Job
	// History: the shell's history, oldest first, answering History().
	History
	// Completions: candidates answering Complete(ID, ...). Word is the end
	// of the command line they replace, as typed; each Completion says what
	// to put in its place.
	Completions
	// Pager: command ID's output went to the pager (Options.Pager), and its
	// reading changed State: "open" (Output with Stream "pager" follows),
	// "paused" (read as far as wanted; PagerMore reads on), "end" (read to
	// the end) or "closed" (PagerClose, or another command ran, before the
	// end). Lines counts the lines read. PagerSearch is answered with
	// "found" (Lines is the matching line) or "notfound".
	Pager
)

// Completion is one candidate for the word being completed.
type Completion struct {
	Label   string `json:"label"`  // as shown: a file name, a command
	Insert  string `json:"insert"` // replaces Word, quoted as needed
	NoSpace bool   `json:"nospace,omitempty"`
}

type Event struct {
	Kind      EventKind
	ID        int
	Stream    string // "stdout", "stderr" or "pager"
	Data      string
	Code      int
	Dir       string
	Echo      bool
	Canonical bool
	Alternate bool
	Pgid      int
	Name      string // the group leader's command name, if known
	Entries   []string
	Word      string
	Items     []Completion
	State     string
	Lines     int
}

var ErrBusy = errors.New("a command is already running")

// Session is one Bash process and its pty.
type Session struct {
	cmd    *exec.Cmd
	ptmx   *os.File
	ptyFd  int // ptmx's descriptor, read once so polling never races Close
	req    *os.File
	errR   *os.File
	respR  *os.File
	events chan Event

	mu      sync.Mutex
	running int              // ID of the running command, 0 if idle
	started int              // ID of the command bash has actually started
	pending map[int]*pending // commands waiting for all three "done" signals
	closed  bool
	halting int          // ID of the command Stop is ending, 0 if none
	words   map[int]word // completion requests: the word each completes

	// While completing in a program (completeInProgram), the running
	// command's terminal output goes to capture instead of to Events.
	capture   *readline.Completion
	captureID int
	ptyMu     sync.Mutex // held while writing to the pty, and through a capture
	inputrc   string     // file given to programs as $INPUTRC

	pagerOn bool                  // whether Options.Pager was given
	pagers  map[int]*pager.Stream // open pager streams, by command ID
	paging  *paging               // the pager whose output is coming in
	rows    int

	readers sync.WaitGroup
	stop    chan struct{}
}

// paging is a pager (pager.Main) writing paged output to the terminal.
type paging struct {
	id     int // command
	pid    int
	stream *pager.Stream
}

// A command has finished once the control channel, the pty and the stderr
// pipe have each reported it done. Waiting for all three guarantees every
// byte of its output was delivered before its Exit event.
type pending struct {
	signals int
	code    int
	dir     string
}

type Options struct {
	Bash string   // path to bash; defaults to "bash" on $PATH
	Dir  string   // starting directory
	Env  []string // environment; defaults to os.Environ()
	Cols uint16
	Rows uint16
	// Pager is a shell command to set as $PAGER and $GIT_PAGER, one that runs
	// pager.Main. Paged output then comes as Output with Stream "pager", read
	// as far as PagerMore asks; reading no further holds up the program
	// writing it. Without it, $PAGER is cat.
	Pager string
}

// Start launches bash. Read events from Events until a Closed event.
func Start(opts Options) (*Session, error) {
	if opts.Bash == "" {
		opts.Bash = "bash"
	}
	if opts.Env == nil {
		opts.Env = os.Environ()
	}
	if opts.Cols == 0 {
		opts.Cols = 80
	}
	if opts.Rows == 0 {
		opts.Rows = 24
	}

	nonceBytes := make([]byte, 8)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	nonce := hex.EncodeToString(nonceBytes)

	// Programs using readline load this, so completion can talk to them.
	inputrc, err := os.CreateTemp("", "console-inputrc-")
	if err != nil {
		return nil, err
	}
	_, err = inputrc.WriteString(readline.Inputrc(opts.Env))
	inputrc.Close()
	if err != nil {
		os.Remove(inputrc.Name())
		return nil, err
	}

	env := withoutVars(opts.Env, "TERM", "PAGER", "GIT_PAGER", "MANPAGER", "PROMPT_COMMAND", "INPUTRC")
	if opts.Pager != "" {
		env = append(env, "PAGER="+opts.Pager, "GIT_PAGER="+opts.Pager)
	} else {
		// Pagers take over the screen; print straight into the output.
		env = append(env, "PAGER=cat", "GIT_PAGER=cat")
	}
	cleanup := func() { os.Remove(inputrc.Name()) }

	ptmx, tty, err := pty.Open()
	if err != nil {
		cleanup()
		return nil, err
	}
	if err := pty.Setsize(ptmx, &pty.Winsize{Cols: opts.Cols, Rows: opts.Rows}); err != nil {
		return nil, err
	}

	// Bash reads requests on stdin, and gets fds 3 and 4 for responses and
	// command stderr and fd 5 for server.bash; we keep the other ends.
	reqR, reqW, _ := os.Pipe()
	respR, respW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	scriptR, scriptW, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	// server.bash is the rcfile. It sources the user's startup files itself
	// (as for a login shell) so it controls their stdin and the prompts.
	cmd := exec.Command(opts.Bash, "--noediting", "--rcfile", "/dev/fd/5", "-i")
	cmd.Dir = opts.Dir
	cmd.Env = append(env,
		// Advertise a capable terminal and degrade gracefully, rather than
		// TERM=dumb, which turns off colour in most programs.
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"RAGGEDY_NONCE="+nonce,
		"INPUTRC="+inputrc.Name(),
	)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = reqR, tty, tty
	cmd.ExtraFiles = []*os.File{respW, errW, scriptR}
	// A new session with the pty (stdout, fd 1) as its controlling terminal,
	// so bash does job control on it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}

	err = cmd.Start()
	for _, f := range []*os.File{tty, reqR, respW, errW, scriptR} {
		f.Close()
	}
	if err != nil {
		ptmx.Close()
		cleanup()
		return nil, err
	}
	// The script is smaller than the pipe buffer, so this doesn't block.
	_, err = io.WriteString(scriptW, serverScript)
	scriptW.Close()
	if err != nil {
		cmd.Process.Kill()
		return nil, err
	}

	s := &Session{
		cmd:     cmd,
		ptmx:    ptmx,
		ptyFd:   int(ptmx.Fd()),
		req:     reqW,
		errR:    errR,
		respR:   respR,
		events:  make(chan Event, 64),
		pending: make(map[int]*pending),
		words:   make(map[int]word),
		inputrc: inputrc.Name(),
		pagerOn: opts.Pager != "",
		pagers:  make(map[int]*pager.Stream),
		rows:    int(opts.Rows),
		stop:    make(chan struct{}),
	}

	s.readers.Add(3)
	go s.readStream(ptmx, "stdout", nonce)
	go s.readStream(errR, "stderr", nonce)
	go s.readControl(respR)
	go s.poll()
	go s.wait()
	return s, nil
}

// Events delivers everything that happens in the session, in order, ending
// with a Closed event.
func (s *Session) Events() <-chan Event { return s.events }

// emit sends an event unless the session has shut down.
func (s *Session) emit(e Event) {
	select {
	case s.events <- e:
	case <-s.stop:
	}
}

// Run starts a command. Only one runs at a time.
func (s *Session) Run(id int, command string) error {
	if id <= 0 {
		return fmt.Errorf("invalid command id %d", id)
	}
	if strings.ContainsRune(command, 0) {
		return errors.New("command contains a NUL byte")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session is closed")
	}
	if s.running != 0 {
		return ErrBusy
	}
	// What earlier commands left unread in their pagers goes, as when the
	// next command quits less.
	s.closePagers()
	// The command runs as one brace group, so bash parses all of it before
	// running any of it: a syntax error on line 3 doesn't run lines 1-2. The
	// "{" shares the first line so error messages give the right line number.
	// An empty group is a syntax error, so a command with nothing to run only
	// goes through __rc_start, which keeps $? and adds it to history.
	line := fmt.Sprintf("__rc_start %d %s", id, ansiCQuote(command))
	if !onlyComments(command) {
		line += `; source <(printf '{ %s\n}' "$__rc_cmd") <&"$__rc_tty" >&"$__rc_tty" 2>&"$__rc_err"`
	}
	line += "\n"
	if _, err := io.WriteString(s.req, line); err != nil {
		return err
	}
	s.running = id
	s.pending[id] = &pending{}
	return nil
}

// History asks for the shell's history, answered by a History event. Like
// Complete, it's answered by bash between commands.
func (s *Session) History() error {
	return s.request("__rc_history </dev/null >/dev/null 2>&1\n")
}

// Complete asks for completions of the last word of before, the command line
// up to the cursor, answered by a Completions event with the same id. While a
// command runs, it completes in the program the command is running, if that
// program is waiting for a line in readline, and fails otherwise.
func (s *Session) Complete(id int, before string) error {
	if strings.ContainsRune(before, 0) {
		return errors.New("command contains a NUL byte")
	}
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if running != 0 {
		return s.completeInProgram(id, before)
	}
	words, cur, line := splitWords(before)
	var b strings.Builder
	// As readline gives them to completion functions: the words as typed,
	// and the word being completed ($2) as typed but for an open quote. The
	// command's name and the word, unquoted, are for finding its compspec
	// and for compgen.
	arg := cur.raw
	if cur.quote != 0 {
		arg = cur.value
	}
	name := cur.value
	if len(words) > 0 {
		name = words[0].value
	}
	fmt.Fprintf(&b, "__rc_complete %d %d %s %s %s %s", id, len(words), ansiCQuote(line), ansiCQuote(name), ansiCQuote(cur.value), ansiCQuote(arg))
	for _, w := range words {
		b.WriteString(" " + ansiCQuote(w.raw))
	}
	b.WriteString(" " + ansiCQuote(cur.raw))
	// Completion functions run with stdin off our request pipe, so they
	// can't read requests, and their output is discarded.
	b.WriteString(" </dev/null >/dev/null 2>&1\n")
	s.mu.Lock()
	s.words[id] = cur
	s.mu.Unlock()
	if err := s.request(b.String()); err != nil {
		s.mu.Lock()
		delete(s.words, id)
		s.mu.Unlock()
		return err
	}
	return nil
}

var ErrNoPrompt = errors.New("the running program isn't waiting for a line in readline")

// completeInProgram asks readline in the foreground program for completions,
// through the terminal (see package readline), without showing the exchange.
func (s *Session) completeInProgram(id int, before string) error {
	pgid, ok := s.foreground()
	tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS)
	// Readline turns off line editing and echo while it reads a line.
	if !ok || pgid == 0 || err != nil || tio.Lflag&(unix.ICANON|unix.ECHO) != 0 || !readline.AtPrompt(pgid) {
		return ErrNoPrompt
	}
	marker := make([]byte, 8)
	rand.Read(marker)
	c := readline.NewCompletion("__rc_" + hex.EncodeToString(marker))

	s.mu.Lock()
	if s.capture != nil {
		s.mu.Unlock()
		return ErrBusy
	}
	s.capture, s.captureID = c, s.running
	s.mu.Unlock()

	go func() {
		s.ptyMu.Lock()
		if _, err := io.WriteString(s.ptmx, c.Request(before)); err == nil {
			select {
			case <-c.Done():
			case <-time.After(2 * time.Second):
			case <-s.stop:
			}
		}
		s.ptyMu.Unlock()
		s.mu.Lock()
		s.capture = nil
		s.mu.Unlock()

		matches := c.Matches()
		items := make([]Completion, 0, len(matches))
		for _, m := range matches {
			// Readline programs mostly append nothing (python adds "(" to callables).
			items = append(items, Completion{Label: m, Insert: m, NoSpace: true})
		}
		s.emit(Event{Kind: Completions, ID: id, Word: readline.Word(before, matches), Items: items})
	}()
	return nil
}

// captured hands output of a command to the capture, if one is under way.
func (s *Session) captured(id int, data []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.capture == nil || id != s.captureID {
		return false
	}
	s.capture.Write(data)
	return true
}

// request writes a line that isn't a command. Bash only reads it between
// commands, so it's refused while one runs.
func (s *Session) request(line string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session is closed")
	}
	if s.running != 0 {
		return ErrBusy
	}
	_, err := io.WriteString(s.req, line)
	return err
}

var ErrNotStarted = errors.New("no command has started")

// Input writes to the running command's terminal as if typed.
// "\x04" at the start of a line is EOF.
//
// It fails until bash has started the command: input that reaches the
// terminal while bash is still reading the request line could interrupt
// that read (^C) or end up as stdin of the wrong command.
func (s *Session) Input(data string) error {
	s.mu.Lock()
	ok := s.running != 0 && s.started == s.running
	s.mu.Unlock()
	if !ok {
		return ErrNotStarted
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	_, err := io.WriteString(s.ptmx, data)
	return err
}

// Interrupt sends ^C to the running command, as if typed at a terminal.
// Like Input, it does nothing until the command has started.
func (s *Session) Interrupt() error {
	err := s.Input("\x03")
	if err == ErrNotStarted {
		return nil
	}
	if err == nil {
		s.closeRunningPager()
	}
	return err
}

// closeRunningPager closes the running command's pager, if it's paging, so
// output held for it stops holding up the command once it's interrupted.
func (s *Session) closeRunningPager() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != 0 {
		s.closePager(s.running)
	}
}

// Stop ends the running command, escalating until it has finished: the
// foreground process group gets SIGINT, then SIGTERM after a second, then
// SIGKILL after another. Each new group the command starts (as in "a; b") is
// stopped the same way, and SIGINT, unlike the others, also makes bash abandon
// the rest of a list or loop. While bash itself is in the foreground (a
// builtin or function), it gets ^C, since signalling bash's own group would
// end the session.
//
// Unlike Interrupt, the signals don't go through the terminal, so they work
// on programs that read keys themselves.
func (s *Session) Stop() {
	s.mu.Lock()
	id := s.running
	if id == 0 || s.halting == id || s.closed {
		s.mu.Unlock()
		return
	}
	s.halting = id
	s.closePager(id)
	s.mu.Unlock()
	go s.halt(id)
}

func (s *Session) halt(id int) {
	const step = time.Second
	ladder := []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL}
	var target int     // group being stopped
	var rung int       // next signal in the ladder for target
	var next time.Time // when to send it
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		s.mu.Lock()
		running, started := s.running, s.started
		if running != id {
			s.halting = 0
		}
		s.mu.Unlock()
		if running != id {
			return
		}
		if started == id {
			if pgid, ok := s.foreground(); ok && time.Now().After(next) {
				if pgid != target {
					target, rung = pgid, 0
				}
				if pgid == 0 {
					s.Input("\x03")
				} else if rung < len(ladder) {
					syscall.Kill(-pgid, ladder[rung])
					rung++
				}
				next = time.Now().Add(step)
			}
		}
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
	}
}

// foreground returns the pty's foreground process group, or 0 if it's bash's.
func (s *Session) foreground() (int, bool) {
	pgid, err := unix.IoctlGetInt(s.ptyFd, unix.TIOCGPGRP)
	if err != nil || pgid <= 0 {
		return 0, false
	}
	if pgid == s.cmd.Process.Pid {
		return 0, true
	}
	return pgid, true
}

// Resize sets the pty size, which signals SIGWINCH to the foreground job.
func (s *Session) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return errors.New("invalid size")
	}
	s.mu.Lock()
	s.rows = int(rows)
	s.mu.Unlock()
	return pty.Setsize(s.ptmx, &pty.Winsize{Cols: cols, Rows: rows})
}

// startPaging takes the output of the pager pid, which command id started,
// until it ends. Paged output outside a command (none is running) is left to
// print.
func (s *Session) startPaging(id, pid int) {
	s.endPaging()
	s.mu.Lock()
	if id == 0 || id != s.running || s.closed {
		s.mu.Unlock()
		return
	}
	// A few screens at first: short output reads to the end at once.
	stream := pager.NewStream(3 * s.rows)
	if old := s.pagers[id]; old != nil {
		old.Close()
	}
	s.pagers[id] = stream
	s.paging = &paging{id: id, pid: pid, stream: stream}
	s.mu.Unlock()
	s.emit(Event{Kind: Pager, ID: id, State: "open"})
	go s.readPager(id, stream)
}

// paged passes output of command id to its pager stream, if it's paged, and
// reports whether it was. This can block until the client wants more, which
// holds up the program writing it.
func (s *Session) paged(id int, data []byte) bool {
	s.mu.Lock()
	p := s.paging
	s.mu.Unlock()
	if p == nil || p.id != id {
		return false
	}
	p.stream.Write(data)
	return true
}

// endPaging ends the paged output coming in, if any.
func (s *Session) endPaging() {
	s.mu.Lock()
	p := s.paging
	s.paging = nil
	s.mu.Unlock()
	if p != nil {
		p.stream.EndInput()
	}
}

func (s *Session) readPager(id int, stream *pager.Stream) {
	eof, lines := stream.Run(pager.Handler{
		Out:    func(data []byte) { s.emit(Event{Kind: Output, ID: id, Stream: "pager", Data: string(data)}) },
		Paused: func(lines int) { s.emit(Event{Kind: Pager, ID: id, State: "paused", Lines: lines}) },
		Found: func(line int, found bool) {
			if found {
				s.emit(Event{Kind: Pager, ID: id, State: "found", Lines: line})
			} else {
				s.emit(Event{Kind: Pager, ID: id, State: "notfound"})
			}
		},
	})
	s.mu.Lock()
	if s.pagers[id] == stream {
		delete(s.pagers, id)
	}
	s.mu.Unlock()
	state := "closed"
	if eof {
		state = "end"
	}
	s.emit(Event{Kind: Pager, ID: id, State: state, Lines: lines})
}

// PagerMore reads lines more lines of command id's paged output.
func (s *Session) PagerMore(id, lines int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pagers[id]; p != nil && lines > 0 {
		p.More(lines)
	}
}

// searchLimit is how many lines a search looks through before giving up, so
// one search sends at most this much more output to the client.
const searchLimit = 200_000

// PagerSearch reads command id's paged output on until a line contains
// query (see pager.Matcher), then a screen more. A Pager event with State
// "found" (Lines is the line) or "notfound" (not in the next searchLimit
// lines, or before the end) answers it.
func (s *Session) PagerSearch(id int, query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pagers[id]; p != nil && query != "" {
		p.Search(query, searchLimit, s.rows)
	}
}

// PagerClose stops reading command id's paged output, which ends the program
// writing it as quitting less would.
func (s *Session) PagerClose(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closePager(id)
}

// closePager closes command id's pager stream, discarding what's still to
// come, and asks the pager to quit if it's still writing. s.mu is held.
func (s *Session) closePager(id int) {
	if p := s.pagers[id]; p != nil {
		p.Close()
	}
	if p := s.paging; p != nil && p.id == id && p.pid > 0 {
		// Anything can write a marker, so only signal a process that's part
		// of what's running: in the terminal's foreground process group.
		if pgid, err := syscall.Getpgid(p.pid); err == nil {
			if fg, ok := s.foreground(); ok && fg != 0 && fg == pgid {
				syscall.Kill(p.pid, syscall.SIGTERM)
			}
		}
	}
}

// closePagers closes every pager stream. s.mu is held.
func (s *Session) closePagers() {
	for id := range s.pagers {
		s.closePager(id)
	}
}

// Close ends the session as closing a terminal would: every process in it
// gets SIGHUP (see hangup), bash and its jobs alike, even after bash has
// exited by itself. Bash is killed if it hasn't exited shortly after.
func (s *Session) Close() error {
	hangup(s.cmd.Process.Pid)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	s.req.Close()
	select {
	case <-s.stop:
	case <-time.After(2 * time.Second):
		s.cmd.Process.Kill()
	}
	return nil
}

func (s *Session) readStream(r *os.File, stream, nonce string) {
	defer s.readers.Done()
	sp := newSplitter(nonce,
		func(id int, data []byte) {
			if r == s.ptmx && (s.captured(id, data) || s.paged(id, data)) {
				return
			}
			s.emit(Event{Kind: Output, ID: id, Stream: stream, Data: string(data)})
		},
		func(id int) { s.signal(id, nil) },
	)
	if r == s.ptmx {
		sp.start = func(id int) {
			s.mu.Lock()
			s.started = id
			s.mu.Unlock()
		}
		sp.screen = func(id int, alternate bool) {
			s.emit(Event{Kind: Screen, ID: id, Alternate: alternate})
		}
		if s.pagerOn {
			sp.page = func(id, pid int, end bool) {
				if end {
					s.endPaging()
				} else {
					s.startPaging(id, pid)
				}
			}
			// A pager that was killed never says it ended.
			done := sp.done
			sp.done = func(id int) {
				s.endPaging()
				done(id)
			}
		}
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			sp.Write(buf[:n])
		}
		if err != nil {
			// The pty returns EIO once bash and everything it started
			// have closed the terminal.
			return
		}
	}
}

func (s *Session) readControl(r io.Reader) {
	defer s.readers.Done()
	br := bufio.NewReader(r)
	field := func() (string, error) {
		f, err := br.ReadString(0)
		return strings.TrimSuffix(f, "\x00"), err
	}
	for {
		kind, err := field()
		if err != nil {
			return
		}
		switch kind {
		case "ready":
			dir, _ := field()
			s.emit(Event{Kind: Ready, Dir: dir})
		case "done":
			idStr, _ := field()
			codeStr, _ := field()
			dir, err := field()
			if err != nil {
				return
			}
			id, _ := strconv.Atoi(idStr)
			code, _ := strconv.Atoi(codeStr)
			s.signal(id, &pending{code: code, dir: dir})
		case "history":
			text, err := field()
			if err != nil {
				return
			}
			s.emit(Event{Kind: History, Entries: parseHistory(text)})
		case "completions":
			idStr, _ := field()
			opts, _ := field()
			id, _ := strconv.Atoi(idStr)
			countStr, _ := field()
			count, _ := strconv.Atoi(countStr)
			items := make([]string, 0, min(count, 1000))
			for range count {
				f, err := field()
				if err != nil {
					return
				}
				items = append(items, f)
			}
			s.mu.Lock()
			w := s.words[id]
			delete(s.words, id)
			s.mu.Unlock()
			s.emit(Event{Kind: Completions, ID: id, Word: w.raw, Items: completions(w, items, opts)})
		}
	}
}

// signal records one of the three "done" signals for a command, with the
// result if it came from the control channel, and emits Exit after the last.
func (s *Session) signal(id int, result *pending) {
	s.mu.Lock()
	p, ok := s.pending[id]
	if !ok {
		s.mu.Unlock()
		return
	}
	p.signals++
	if result != nil {
		p.code, p.dir = result.code, result.dir
	}
	if p.signals < 3 {
		s.mu.Unlock()
		return
	}
	delete(s.pending, id)
	if s.running == id {
		s.running = 0
	}
	s.mu.Unlock()
	s.emit(Event{Kind: Exit, ID: id, Code: p.code, Dir: p.dir})
}

// poll watches the pty's termios flags and foreground process group.
//
// A program that turns off echo but keeps line editing on is almost always
// asking for a password; one that turns off canonical mode is reading keys
// itself. The foreground group says which pipeline of a command is running.
//
// Polling is crude, but Linux has no notification for either.
func (s *Session) poll() {
	var last *Event
	lastJob := Event{ID: -1}
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		if tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS); err == nil {
			e := Event{
				Kind:      Mode,
				Echo:      tio.Lflag&unix.ECHO != 0,
				Canonical: tio.Lflag&unix.ICANON != 0,
			}
			if last == nil || last.Echo != e.Echo || last.Canonical != e.Canonical {
				last = &e
				s.emit(e)
			}
		}

		s.mu.Lock()
		id := s.running
		if s.started != id {
			id = 0
		}
		s.mu.Unlock()
		if id == 0 {
			continue
		}
		pgid, ok := s.foreground()
		if !ok || (id == lastJob.ID && pgid == lastJob.Pgid) {
			continue
		}
		lastJob = Event{Kind: Job, ID: id, Pgid: pgid}
		if pgid != 0 {
			lastJob.Name = processName(pgid)
		}
		s.emit(lastJob)
	}
}

// processName returns a process's command name, or "" where /proc isn't
// available.
func processName(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (s *Session) wait() {
	err := s.cmd.Wait()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	}
	s.mu.Lock()
	s.closed = true
	s.closePagers()
	s.mu.Unlock()
	// Deliver remaining output, but jobs bash left running may hold the pty
	// or stderr pipe open, so don't wait on them forever.
	done := make(chan struct{})
	go func() { s.readers.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	s.events <- Event{Kind: Closed, Code: code}
	close(s.stop)
	for _, f := range []*os.File{s.ptmx, s.req, s.errR, s.respR} {
		f.Close()
	}
	os.Remove(s.inputrc)
}

// ansiCQuote quotes s as a bash $'...' string, which can represent any byte
// except NUL and keeps the request on one line.
// onlyComments reports whether command is blank lines and comments, which
// bash would parse as nothing to run. A "#" only starts a comment at the
// start of a word, and the first word of a line is what's checked here.
func onlyComments(command string) bool {
	for _, line := range strings.Split(command, "\n") {
		line = strings.TrimLeft(line, " \t\r")
		if line != "" && line[0] != '#' {
			return false
		}
	}
	return true
}

func ansiCQuote(s string) string {
	var b strings.Builder
	b.WriteString("$'")
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' || c == '\'':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

func withoutVars(env []string, names ...string) []string {
	out := make([]string, 0, len(env))
outer:
	for _, kv := range env {
		for _, n := range names {
			if strings.HasPrefix(kv, n+"=") {
				continue outer
			}
		}
		out = append(out, kv)
	}
	return out
}
