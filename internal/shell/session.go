// Package shell runs an interactive bash or fish as a headless session:
// commands go in over a control channel, and their stdout and stderr come back
// separately and attributed to the command that produced them.
package shell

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
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/raggedy/console/internal/browse"
	"github.com/raggedy/console/internal/pager"
	"github.com/raggedy/console/internal/readline"
	"github.com/raggedy/console/internal/vt"
)

// EventKind says which fields of an Event are set.
type EventKind int

const (
	// Ready: the shell has started. Dir is set.
	Ready EventKind = iota
	// Output: ID (0 for output outside any command), Stream and Data are set.
	Output
	// Exit: command ID finished. Code and Dir are set.
	Exit
	// Mode: command ID's terminal changed its line discipline. Echo and
	// Canonical are set. A command's terminal starts with both on.
	// LineEditor is set when it reads a line in a line editor we drive
	// (readline), so input to it is lines, as in canonical mode, though
	// its terminal is raw.
	Mode
	// Closed: the shell exited. Code is set. No events follow.
	Closed
	// Screen: the program running as command ID switched to or from the
	// alternate screen, as full-screen programs do. Alternate is set. It
	// follows the Output that includes the switch.
	Screen
	// Keys: the program running as command ID changed how it wants keys and
	// pastes sent. KeyModes is set. It follows the Output that includes the
	// change. A command starts with the zero KeyModes.
	Keys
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
	// Suggestion: answers Suggest(ID, ...). Data is the suggested command
	// line, which starts with the one given, or "" for none.
	Suggestion
	// Stuck: the shell hasn't said it's ready StartTimeout after starting,
	// as when a startup file waits for something. Data is the end of what
	// it wrote, to its terminal (fish's is otherwise never shown) and its
	// stderr. Ready may still follow.
	Stuck
	// Dir: the shell went back or forward through the directories it's been
	// in, answering Move. Dir is set.
	Dir
	// Browse: a program asked to open a web page, through $BROWSER
	// (Options.Browser), while command ID ran (0 if none). Data is its URL.
	Browse
)

// StartTimeout is how long a shell may take to start before it's Stuck.
var StartTimeout = 10 * time.Second

// maxEarly bounds what's kept of a shell's terminal output before it's ready.
const maxEarly = 4096

// Completion is one candidate for the word being completed.
type Completion struct {
	Label   string `json:"label"`  // as shown: a file name, a command
	Insert  string `json:"insert"` // replaces Word, quoted as needed
	NoSpace bool   `json:"nospace,omitempty"`
	Detail  string `json:"detail,omitempty"` // what it is, if the shell says
}

type Event struct {
	Kind      EventKind
	ID        int
	Stream    string // "stdout", "stderr", "pager", or "stdin": input, echoed by us
	Data      string
	Code      int
	Dir       string
	Echo      bool
	Canonical bool
	// LineEditor: see Mode.
	LineEditor bool
	Alternate  bool
	KeyModes   KeyModes
	Pgid       int
	Name       string // the group leader's command name, if known
	Entries    []string
	Word       string
	Items      []Completion
	State      string
	Lines      int
}

var ErrBusy = errors.New("a command is already running")

// Session is one shell process and its pty.
type Session struct {
	cmd    *exec.Cmd
	fish   bool // the shell is fish, not bash
	ptmx   *os.File
	ptyFd  int // ptmx's descriptor, read once so polling never races Close
	req    *os.File
	errR   *os.File
	respR  *os.File
	events chan Event

	mu      sync.Mutex
	running int              // ID of the running command, 0 if idle
	started int              // ID of the command the shell has actually started
	pending map[int]*pending // commands waiting for all three "done" signals
	closed  bool
	halting int       // ID of the command Stop is ending, 0 if none
	runAt   time.Time // when the running command was sent to fish
	// History was asked for while a command ran, to answer once it's done.
	historyLater bool
	exitCode     *int         // the status fish 3 exits with, if it said
	ready        bool         // the shell has said it's ready
	early        []byte       // the end of its terminal output until then
	words        map[int]word // completion requests: the word each completes
	// Fish works out one suggestion at a time; while it does, only the
	// latest of those asked for since waits (see Suggest).
	suggesting  bool
	nextSuggest *suggestion
	// Completions and suggestions fish is working out, oldest first, and a
	// command run asked for meanwhile, which waits while fish is
	// interrupted to drop them (see Run).
	asked       []fishAsk
	runLater    *runLater
	cancelTimer *time.Timer
	// The terminal's modes once the shell's startup files have run, which
	// each command starts with, whatever the last one left behind.
	modes *unix.Termios

	// While completing in a program (completeInProgram), the running
	// command's terminal output goes to capture instead of to Events.
	capture   *readline.Completion
	captureID int
	// The command whose program reads lines in readline, by poll; and,
	// once lines are sent to it, how many of its echoes of them to drop.
	lineEditor  int
	echoes      int
	echoesUntil time.Time
	queued      []queuedInput // input waiting for the line editor
	queuedFor   int           // the command it's for
	outputAt    time.Time     // when the pty last had output
	ptyMu       sync.Mutex    // held while writing to the pty, and through a capture
	tmp         string        // directory of the session's files (Start)

	pagerOn bool                  // whether Options.Pager was given
	openKey string                // the browser's key, in its markers
	answers chan string           // to programs' queries: see answerQueries
	colors  Colors                // the client's
	pagers  map[int]*pager.Stream // open pager streams, by command ID
	paging  *paging               // the pager whose output is coming in
	rows    int

	readers sync.WaitGroup
	stop    chan struct{}
	wake    chan struct{} // a command was sent to run: see poll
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
	// Shell is the path to bash or fish, or its name on $PATH; it's fish if
	// its name starts with "fish". The default is bash.
	Shell string
	Dir   string   // starting directory
	Env   []string // environment; defaults to os.Environ()
	Cols  uint16
	Rows  uint16
	// Pager is the path of a program that runs pager.Main when it's run by
	// the name pager.Name (pager.Invoked). $PAGER and $GIT_PAGER are a link to
	// it by that name (or a copy: see linkOrCopy), a plain path, so `cmd | $PAGER` works in fish too,
	// which doesn't split variables into words. Paged output then comes as
	// Output with Stream "pager", read as far as PagerMore asks; reading no
	// further holds up the program writing it. Without it, $PAGER is cat.
	Pager string
	// Browser is the path of a program that runs browse.Main when it's run
	// by the name browse.Name. $BROWSER is a link to it by that name, and
	// pages it's asked to open come as Browse events.
	Browser string
}

// IsFish reports whether a shell (Options.Shell) is fish.
func IsFish(shell string) bool {
	return strings.HasPrefix(filepath.Base(shell), "fish")
}

// Start launches the shell. Read events from Events until a Closed event.
func Start(opts Options) (*Session, error) {
	if opts.Shell == "" {
		opts.Shell = "bash"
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
	fish := IsFish(opts.Shell)

	nonceBytes := make([]byte, 8)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	nonce := hex.EncodeToString(nonceBytes)
	// The browser's key, which commands have (the nonce is the shell's).
	keyBytes := make([]byte, 8)
	if _, err := rand.Read(keyBytes); err != nil {
		return nil, err
	}
	openKey := hex.EncodeToString(keyBytes)

	// Files for the session: an inputrc, which programs using readline
	// load, so completion can talk to them; and for fish, its hook (see
	// fishFiles).
	tmp, err := os.MkdirTemp("", "console-")
	if err != nil {
		return nil, err
	}
	inputrc := filepath.Join(tmp, "inputrc")
	err = os.WriteFile(inputrc, []byte(readline.Inputrc(opts.Env)), 0o600)
	if err == nil && fish {
		err = fishFiles(tmp, fishScript)
	}
	pagerLink := filepath.Join(tmp, pager.Name)
	if err == nil && opts.Pager != "" {
		err = linkOrCopy(opts.Pager, pagerLink)
	}
	browserLink := filepath.Join(tmp, browse.Name)
	if err == nil && opts.Browser != "" {
		err = linkOrCopy(opts.Browser, browserLink)
	}
	if err != nil {
		os.RemoveAll(tmp)
		return nil, err
	}

	env := withoutVars(opts.Env, "TERM", "PAGER", "GIT_PAGER", "MANPAGER", "PROMPT_COMMAND", "INPUTRC", browse.KeyVar)
	if opts.Browser != "" {
		env = append(withoutVars(env, "BROWSER"), "BROWSER="+browserLink, browse.KeyVar+"="+openKey)
	}
	if opts.Pager != "" {
		cmd := shellWord(pagerLink)
		env = append(env, "PAGER="+cmd, "GIT_PAGER="+cmd)
	} else {
		// Pagers take over the screen; print straight into the output.
		env = append(env, "PAGER=cat", "GIT_PAGER=cat")
	}
	if fish {
		env = fishEnv(env, tmp)
	}
	cleanup := func() { os.RemoveAll(tmp) }

	ptmx, tty, err := pty.Open()
	if err != nil {
		cleanup()
		return nil, err
	}
	if err := pty.Setsize(ptmx, &pty.Winsize{Cols: opts.Cols, Rows: opts.Rows}); err != nil {
		return nil, err
	}
	if err := takeLineDiscipline(ptmx); err != nil {
		return nil, err
	}

	reqR, reqW, _ := os.Pipe()
	respR, respW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	scriptR, scriptW, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	var cmd *exec.Cmd
	script := bashScript
	if fish {
		// Fish serves the requests on fd 4 in a loop (server.fish).
		// Commands' stderr is fish's: the pipe. Fd 3 is for responses. The
		// script is the init command itself, run after the user's config
		// files: read from a descriptor, as bash's is, it was found empty
		// when the server ran in a console session on some systems.
		script = ""
		cmd = exec.Command(opts.Shell, "--login", "--init-command", fishScript)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, errW
		cmd.ExtraFiles = []*os.File{respW, reqR}
	} else {
		// Bash reads requests on stdin, and gets fds 3 and 4 for responses
		// and command stderr and fd 5 for server.bash. server.bash is the
		// rcfile. It sources the user's startup files itself (as for a login
		// shell) so it controls their stdin and the prompts.
		cmd = exec.Command(opts.Shell, "--noediting", "--rcfile", "/dev/fd/5", "-i")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = reqR, tty, tty
		cmd.ExtraFiles = []*os.File{respW, errW, scriptR}
	}
	cmd.Dir = opts.Dir
	cmd.Env = append(env,
		// Advertise a capable terminal and degrade gracefully, rather than
		// TERM=dumb, which turns off colour in most programs.
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"RAGGEDY_NONCE="+nonce,
		"INPUTRC="+inputrc,
	)
	// A new session with the pty (fd 1) as its controlling terminal, so the
	// shell does job control on it.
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
	_, err = io.WriteString(scriptW, script)
	scriptW.Close()
	if err != nil {
		cmd.Process.Kill()
		return nil, err
	}

	s := &Session{
		cmd:     cmd,
		fish:    fish,
		ptmx:    ptmx,
		ptyFd:   int(ptmx.Fd()),
		req:     reqW,
		errR:    errR,
		respR:   respR,
		events:  make(chan Event, 64),
		pending: make(map[int]*pending),
		words:   make(map[int]word),
		tmp:     tmp,
		pagerOn: opts.Pager != "",
		openKey: openKey,
		answers: make(chan string, 16),
		colors:  Colors{Fg: "#1b1b1b", Bg: "#ffffff"}, // till the client says
		pagers:  make(map[int]*pager.Stream),
		rows:    int(opts.Rows),
		stop:    make(chan struct{}),
		wake:    make(chan struct{}, 1),
	}

	s.readers.Add(3)
	go s.readStream(ptmx, "stdout", nonce)
	go s.readStream(errR, "stderr", nonce)
	go s.readControl(respR)
	go s.answerQueries()
	go s.poll()
	go s.wait()
	go s.watchStart()
	return s, nil
}

// watchStart says the shell is Stuck if it isn't ready in time.
func (s *Session) watchStart() {
	select {
	case <-time.After(StartTimeout):
	case <-s.stop:
		return
	}
	s.mu.Lock()
	stuck := !s.ready && !s.closed
	early := string(s.early)
	s.mu.Unlock()
	if stuck {
		s.emit(Event{Kind: Stuck, Data: early})
	}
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
	var err error
	switch {
	case s.fish && len(s.asked) > 0:
		s.interruptAsked(id, command)
	case s.fish:
		err = s.fishRequest("run", strconv.Itoa(id), command)
		s.runAt = time.Now()
	default:
		err = s.bashRun(id, command)
	}
	if err != nil {
		return err
	}
	s.running = id
	s.pending[id] = &pending{}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}

// History asks for the shell's history, answered by a History event. The
// shell answers between commands: asked while one runs, it answers once it
// has finished.
func (s *Session) History() error {
	var err error
	if s.fish {
		err = s.request("history")
	} else {
		err = s.bashHistory()
	}
	if err == ErrBusy {
		s.mu.Lock()
		s.historyLater = true
		s.mu.Unlock()
		return nil
	}
	return err
}

// ProgramHistory asks for the history of the program command in runs in
// its terminal's foreground (see programHistory), answered by a History
// event with its id.
func (s *Session) ProgramHistory(in int) error {
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if in == 0 || in != running {
		return ErrNotRunning
	}
	var entries []string
	if pgid, _ := s.foreground(); pgid != 0 {
		entries = programHistory(pgid)
	}
	s.emit(Event{Kind: History, ID: in, Entries: entries})
	return nil
}

// Move goes back (or forward) through the directories the shell has been
// in, as fish's prevd and nextd (Alt-Left and Alt-Right) do, as no command:
// none is run, or added to history. Answered by a Dir event, with the
// directory it's in, moved or not. Not while a command runs.
func (s *Session) Move(back bool) error {
	step := "next"
	if back {
		step = "prev"
	}
	if s.fish {
		return s.request("dir", step)
	}
	return s.request("__rc_dir " + step + " </dev/null >/dev/null 2>&1\n")
}

// Complete asks for completions of the last word of before, a line up to
// the cursor, answered by a Completions event with the same id. With in 0,
// before is a command line, for the shell, which can't answer while a command
// runs. Otherwise it's a line typed to command in, completed by its program
// if that's waiting for a line in readline; it fails otherwise.
func (s *Session) Complete(id, in int, before string) error {
	if strings.ContainsRune(before, 0) {
		return errors.New("command contains a NUL byte")
	}
	if in != 0 {
		s.mu.Lock()
		running := s.running
		s.mu.Unlock()
		if in != running {
			return ErrNotRunning
		}
		return s.completeInProgram(id, before)
	}
	if s.fish {
		return s.ask(Completions, id, "complete", strconv.Itoa(id), before)
	}
	return s.bashComplete(id, before)
}

// Suggest asks what to suggest for a command line being typed, with the
// cursor at its end, as fish's autosuggestions do: answered by a Suggestion
// event with the same id. Only fish suggests; bash's answer is always none.
func (s *Session) Suggest(id int, line string) error {
	if strings.ContainsRune(line, 0) {
		return errors.New("command contains a NUL byte")
	}
	if !s.fish {
		go s.emit(Event{Kind: Suggestion, ID: id})
		return nil
	}
	// One is asked for at each key typed, and fish works them out one at a
	// time, each taking a while where commands are many or slow to list
	// (Windows' on WSL): queued, they'd hold up the command run after.
	s.mu.Lock()
	if s.suggesting {
		if old := s.nextSuggest; old != nil {
			go s.emit(Event{Kind: Suggestion, ID: old.id})
		}
		s.nextSuggest = &suggestion{id, line}
		s.mu.Unlock()
		return nil
	}
	s.suggesting = true
	s.mu.Unlock()
	err := s.ask(Suggestion, id, "suggest", strconv.Itoa(id), line)
	if err != nil {
		s.mu.Lock()
		s.suggesting = false
		s.mu.Unlock()
	}
	return err
}

// fishAsk is a completion or suggestion asked of fish.
type fishAsk struct {
	kind EventKind // Completions or Suggestion
	id   int
}

// runLater is a command to run once fish has dropped what it was asked.
type runLater struct {
	id      int
	command string
}

// askTimeout is how long a command waits for fish to be interrupted.
const askTimeout = 2 * time.Second

// interruptAsked interrupts fish, which is working out completions or
// suggestions, before command id runs: they're for a command line that's
// now been run, and they can take seconds (Tab on an empty line, where
// commands are many or slow to list). Fish, interrupted, drops all it was
// doing and says so as it serves again (see server.fish); only then is the
// command sent, which the interrupt would otherwise risk catching. A fish
// that handles SIGINT itself, and isn't interrupted, is waited for only so
// long. s.mu is held.
func (s *Session) interruptAsked(id int, command string) {
	s.runLater = &runLater{id, command}
	// Fish leads its process group, which holds what it runs for itself,
	// but not the commands it runs, each of which has its own.
	syscall.Kill(-s.cmd.Process.Pid, syscall.SIGINT)
	s.cancelTimer = time.AfterFunc(askTimeout, s.askedDropped)
}

// askedDropped answers, with nothing, what fish was asked and dropped, and
// sends the command that was waiting for that.
func (s *Session) askedDropped() {
	s.mu.Lock()
	r := s.runLater
	if r == nil {
		s.mu.Unlock()
		return
	}
	s.runLater = nil
	s.cancelTimer.Stop()
	dropped := s.asked
	s.asked = nil
	if s.nextSuggest != nil {
		dropped = append(dropped, fishAsk{Suggestion, s.nextSuggest.id})
	}
	s.suggesting, s.nextSuggest = false, nil
	if !s.closed {
		s.fishRequest("run", strconv.Itoa(r.id), r.command)
		s.runAt = time.Now()
	}
	s.mu.Unlock()
	for _, a := range dropped {
		s.emit(Event{Kind: a.kind, ID: a.id})
	}
}

// answered takes what fish has answered off s.asked.
func (s *Session) answered(kind EventKind, id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.asked {
		if a == (fishAsk{kind, id}) {
			s.asked = slices.Delete(s.asked, i, i+1)
			return
		}
	}
}

// suggestion is a request for a suggestion waiting its turn.
type suggestion struct {
	id   int
	line string
}

// suggested asks for the suggestion that waited for the last, if any.
func (s *Session) suggested() {
	s.mu.Lock()
	next := s.nextSuggest
	s.suggesting, s.nextSuggest = false, nil
	s.mu.Unlock()
	if next != nil && s.Suggest(next.id, next.line) != nil {
		s.emit(Event{Kind: Suggestion, ID: next.id})
	}
}

var ErrNoPrompt = errors.New("the running program isn't waiting for a line in readline")

// completeInProgram asks readline in the foreground program for completions,
// through the terminal (see package readline), without showing the exchange.
func (s *Session) completeInProgram(id int, before string) error {
	pgid, ok := s.foreground()
	tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS)
	if !ok || pgid == 0 || err != nil || !readline.Modes(tio) || !readline.InUse(pgid) {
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

// request sends a request that isn't a command: a line for bash, or fields
// for fish. The shell only reads it between commands, so it's refused while
// one runs.
func (s *Session) request(fields ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session is closed")
	}
	if s.running != 0 {
		return ErrBusy
	}
	if s.fish {
		return s.fishRequest(fields...)
	}
	_, err := io.WriteString(s.req, fields[0])
	return err
}

// ask sends fish a request answered by an event of kind with id, which
// a command run before it's answered can interrupt (see interruptAsked).
func (s *Session) ask(kind EventKind, id int, fields ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session is closed")
	}
	if s.running != 0 {
		return ErrBusy
	}
	if err := s.fishRequest(fields...); err != nil {
		return err
	}
	s.asked = append(s.asked, fishAsk{kind, id})
	return nil
}

var (
	ErrNotStarted = errors.New("the command hasn't started")
	ErrNotRunning = errors.New("the command isn't running")
)

// Input writes to command id's terminal as if typed. "\x04" at the start of
// a line is EOF. Commands share the session's terminal, so only the running
// command has one.
//
// It fails until the shell has started the command: input that reaches the
// terminal while the shell is still reading the request could interrupt
// that read (^C) or end up as stdin of the wrong command.
func (s *Session) Input(id int, data string) error {
	s.mu.Lock()
	running, started := s.running, s.started
	s.mu.Unlock()
	if id == 0 || id != running {
		return ErrNotRunning
	}
	if started != id {
		return ErrNotStarted
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	if now, ok := s.toLineEditor(id, data); ok {
		data = now
	} else if tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS); err == nil && tio.Lflag&unix.EXTPROC != 0 {
		// The terminal doesn't echo: we do, as stdin, where it's typed.
		if e := echoOf(data, tio); e != "" {
			s.emit(Event{Kind: Output, ID: id, Stream: "stdin", Data: e})
		}
		// Lines read by a program, as its history; not what's typed
		// unseen, like passwords.
		if end := strings.LastIndexByte(data, '\n'); end >= 0 && tio.Lflag&unix.ICANON != 0 && tio.Lflag&unix.ECHO != 0 {
			if pgid, _ := s.foreground(); pgid != 0 {
				for _, line := range strings.Split(data[:end], "\n") {
					remember(pgid, line)
				}
			}
		}
		data = mapInput(data, tio)
	}
	_, err := io.WriteString(s.ptmx, data)
	return err
}

// Interrupt sends ^C to command id, as if typed at its terminal. Like Input,
// it does nothing until the command has started. It closes the command's
// pager, if it's paging, so output held for it stops holding it up.
func (s *Session) Interrupt(id int) error {
	err := s.interrupt(id)
	if err == ErrNotStarted || err == ErrNotRunning {
		return nil
	}
	if err == nil {
		s.mu.Lock()
		s.closePager(id)
		s.mu.Unlock()
	}
	return err
}

// Stop ends command id, if it's running, escalating until it has finished: the
// foreground process group gets SIGINT, then SIGTERM after a second, then
// SIGKILL after another. Each new group the command starts (as in "a; b") is
// stopped the same way, and SIGINT, unlike the others, also makes bash abandon
// the rest of a list or loop. While bash itself is in the foreground (a
// builtin or function), it gets ^C, since signalling bash's own group would
// end the session.
//
// Unlike Interrupt, the signals don't go through the terminal, so they work
// on programs that read keys themselves.
func (s *Session) Stop(id int) {
	s.mu.Lock()
	if id == 0 || id != s.running || s.halting == id || s.closed {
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
					s.interrupt(id)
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

// foreground returns the pty's foreground process group, or 0 if it's the shell's.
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
// EOF ends the shell's input, as Ctrl-D does at a prompt: the shell exits,
// with the last command's status, and Closed follows. Not while a command
// runs.
func (s *Session) EOF() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	if s.running != 0 {
		return ErrBusy
	}
	return s.req.Close()
}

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
		// Its files go once it has: before a server's exit, too.
		select {
		case <-s.stop:
		case <-time.After(2 * time.Second):
		}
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
			if r == s.ptmx {
				if data = s.dropEchoes(id, data); len(data) == 0 {
					return
				}
			}
			// Fish's line editor draws its prompt and command line between
			// commands, for no one.
			if id == 0 {
				s.mu.Lock()
				if !s.ready {
					s.early = append(s.early, data...)
					if n := len(s.early); n > maxEarly {
						s.early = s.early[n-maxEarly:]
					}
				}
				s.mu.Unlock()
			}
			if r == s.ptmx && s.fish && id == 0 {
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
		sp.keys = func(id int, k KeyModes) {
			s.emit(Event{Kind: Keys, ID: id, KeyModes: k})
		}
		sp.query = func(seq *vt.Sequence) {
			s.mu.Lock()
			a := answer(seq, s.rows, s.colors)
			s.mu.Unlock()
			if a != "" {
				select {
				case s.answers <- a:
				default: // a flood of queries: drop it, as a terminal may
				}
			}
		}
		sp.openKey = []byte(s.openKey)
		sp.open = func(id int, url string) {
			s.emit(Event{Kind: Browse, ID: id, Data: url})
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

// answerQueries writes answers to programs' queries (see answer) to the
// terminal, as typed there, in the order asked. Apart from reading the
// terminal, which a program blocked on a full terminal would stop.
func (s *Session) answerQueries() {
	for {
		select {
		case a := <-s.answers:
			s.ptyMu.Lock()
			s.ptmx.WriteString(a)
			s.ptyMu.Unlock()
		case <-s.stop:
			return
		}
	}
}

// SetColors sets the colors programs are told, if they ask the terminal:
// the client's, which change as the system goes light or dark.
func (s *Session) SetColors(c Colors) {
	s.mu.Lock()
	s.colors = c
	s.mu.Unlock()
}

func (s *Session) readControl(r io.Reader) {
	defer s.readers.Done()
	br := bufio.NewReader(r)
	field := func() (string, error) {
		f, err := br.ReadString(0)
		return strings.TrimSuffix(f, "\x00"), err
	}
	// fields reads a count, then that many fields.
	fields := func() ([]string, error) {
		n, err := field()
		if err != nil {
			return nil, err
		}
		count, _ := strconv.Atoi(n)
		out := make([]string, 0, min(count, 1000))
		for range count {
			f, err := field()
			if err != nil {
				return nil, err
			}
			out = append(out, f)
		}
		return out, nil
	}
	for {
		kind, err := field()
		if err != nil {
			return
		}
		switch kind {
		case "ready":
			dir, _ := field()
			if s.fish {
				// Fish 3 serves from its line editor, which has changed
				// them (see server.fish).
				s.resetModes()
			} else {
				s.saveModes()
			}
			s.mu.Lock()
			s.ready, s.early = true, nil
			s.mu.Unlock()
			s.emit(Event{Kind: Ready, Dir: dir})
		case "modes", "latemodes": // fish, as its server loads: answered once saved
			s.saveModes()
			if kind == "latemodes" {
				s.mu.Lock()
				s.modes = externalModes(s.modes)
				s.mu.Unlock()
			}
			s.mu.Lock()
			s.req.Write([]byte{0})
			s.mu.Unlock()
		case "interrupted": // fish, serving again after SIGINT
			// From its line editor, which left its own modes: a command
			// started in them would read keys, not lines.
			s.resetModes()
			// What it was asked before now it skips; Go answers it.
			s.mu.Lock()
			if !s.closed {
				s.fishRequest("resume")
			}
			s.mu.Unlock()
			s.askedDropped()
		case "key": // fish, at its line editor's prompt: to serve
			s.ptyMu.Lock()
			s.ptmx.WriteString(requestKey)
			s.ptyMu.Unlock()
		case "exit": // fish 3, exiting
			codeStr, err := field()
			if err != nil {
				return
			}
			code, err := strconv.Atoi(codeStr)
			if err == nil {
				s.mu.Lock()
				s.exitCode = &code
				s.mu.Unlock()
			}
		case "elapsed": // fish, as a command finishes
			s.mu.Lock()
			ms := time.Since(s.runAt).Milliseconds()
			s.req.WriteString(strconv.FormatInt(ms, 10) + "\x00")
			s.mu.Unlock()
		case "done":
			idStr, _ := field()
			codeStr, _ := field()
			dir, err := field()
			if err != nil {
				return
			}
			id, _ := strconv.Atoi(idStr)
			code, _ := strconv.Atoi(codeStr)
			// The shell doesn't read the terminal, so it's ours to reset
			// between commands.
			s.resetModes()
			s.signal(id, &pending{code: code, dir: dir})
		case "history":
			text, err := field()
			if err != nil {
				return
			}
			s.emit(Event{Kind: History, Entries: parseHistory(text)})
		case "dir":
			dir, err := field()
			if err != nil {
				return
			}
			s.emit(Event{Kind: Dir, Dir: dir})
		case "fishhistory":
			entries, err := fields()
			if err != nil {
				return
			}
			slices.Reverse(entries) // fish gives the newest first
			s.emit(Event{Kind: History, Entries: entries})
		case "suggestion":
			idStr, _ := field()
			text, err := field()
			if err != nil {
				return
			}
			id, _ := strconv.Atoi(idStr)
			s.answered(Suggestion, id)
			s.emit(Event{Kind: Suggestion, ID: id, Data: text})
			s.suggested()
		case "candidates":
			idStr, _ := field()
			word, _ := field()
			id, _ := strconv.Atoi(idStr)
			items, err := fields()
			if err != nil {
				return
			}
			s.answered(Completions, id)
			s.emit(Event{Kind: Completions, ID: id, Word: word, Items: fishCompletions(items)})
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

// saveModes records the terminal's modes for resetModes.
func (s *Session) saveModes() {
	if tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS); err == nil {
		s.mu.Lock()
		s.modes = tio
		s.mu.Unlock()
	}
}

// resetModes puts back the modes saveModes recorded, undoing whatever a
// command changed (stty raw, or a program that crashed in raw mode).
func (s *Session) resetModes() {
	s.mu.Lock()
	tio := s.modes
	s.mu.Unlock()
	if tio != nil {
		unix.IoctlSetTermios(s.ptyFd, unix.TCSETS, tio)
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
	s.mu.Lock()
	later := s.historyLater
	s.historyLater = false
	s.mu.Unlock()
	if later {
		s.History()
	}
}

// poll watches the pty's termios flags and foreground process group.
//
// A program that turns off echo but keeps line editing on is almost always
// asking for a password; one that turns off canonical mode is reading keys
// itself. The foreground group says which pipeline of a command is running.
//
// Polling is crude, but Linux has no notification for either. It's done only
// while a command runs: between commands there's nothing to watch, and a
// timer waking the CPU ten times a second for nothing costs battery.
func (s *Session) poll() {
	const every = 100 * time.Millisecond
	last := Event{ID: -1} // the last Mode
	lastJob := Event{ID: -1}
	// Whether the foreground process group's leader reads lines in
	// readline, as last looked up (reading /proc, so not at every tick).
	editorPgid, editor, editorAt := 0, false, time.Time{}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		s.mu.Lock()
		idle := s.running == 0
		s.mu.Unlock()
		if idle {
			t.Stop()
			select {
			case <-s.stop:
				return
			case <-s.wake:
			}
			t.Reset(every)
		}
		select {
		case <-s.stop:
			return
		case <-t.C:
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
		// Only a command's modes: between commands, fish's line editor
		// has the terminal in raw mode.
		if tio, err := unix.IoctlGetTermios(s.ptyFd, unix.TCGETS); err == nil {
			if id != last.ID {
				// What a command's terminal starts with.
				last = Event{Kind: Mode, ID: id, Echo: true, Canonical: true}
			}
			e := Event{
				Kind:      Mode,
				ID:        id,
				Echo:      tio.Lflag&unix.ECHO != 0,
				Canonical: tio.Lflag&unix.ICANON != 0,
			}
			// Waiting in readline: its terminal modes, and readline loaded.
			// Mistaking a program that reads keys for one in readline would
			// break it, where the other way round it only gets keys as
			// typed, so both must hold. The libraries loaded are looked at
			// again at most every second: pyrepl loads its curses late.
			if readline.Modes(tio) && ok && pgid != 0 {
				if pgid != editorPgid || time.Since(editorAt) > time.Second {
					editorPgid, editorAt, editor = pgid, time.Now(), readline.InUse(pgid)
				}
				e.LineEditor = editor
			}
			s.mu.Lock()
			if e.LineEditor {
				s.lineEditor = id
			} else if s.lineEditor == id {
				s.lineEditor = 0
			}
			waiting := len(s.queued) > 0
			s.mu.Unlock()
			if waiting {
				s.sendQueued(id)
			}
			if e.ID != last.ID || e.Echo != last.Echo || e.Canonical != last.Canonical || e.LineEditor != last.LineEditor {
				last = e
				s.emit(e)
			}
		}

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
	s.mu.Lock()
	if s.exitCode != nil {
		code = *s.exitCode
	}
	s.mu.Unlock()
	// The session's files go before Close returns, which a server's exit
	// may follow at once.
	os.RemoveAll(s.tmp)
	s.events <- Event{Kind: Closed, Code: code}
	close(s.stop)
	for _, f := range []*os.File{s.ptmx, s.req, s.errR, s.respR} {
		f.Close()
	}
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

// shellWord quotes a path for sh, if it must be: unquoted, `cmd | $PAGER`
// works too, as shells don't remove quotes from a variable they expand.
func shellWord(path string) string {
	if plainWord.MatchString(path) {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// plainWord matches a word sh reads as itself, needing no quotes.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// linkOrCopy makes a hard link to a program, or else (on another file
// system) a copy. Not a symbolic link: man, under Ubuntu's AppArmor profile,
// can't run a program kept on NFS, as a home directory may be, even by a link
// from elsewhere, though it can run a copy.
func linkOrCopy(program, path string) error {
	if os.Link(program, path) == nil {
		return nil
	}
	in, err := os.Open(program)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
