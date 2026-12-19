// Package shell runs an interactive bash or fish as a headless session:
// commands go in over a control channel, and their stdout and stderr come back
// separately and attributed to the command that produced them.
package shell

import (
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
	// Completions: candidates answering Complete(Req, ...). Word is the end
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
	// Suggestion: answers Suggest(Req, ...). Data is the suggested command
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
	Req       int    // Completions, Suggestion: the request answered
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
