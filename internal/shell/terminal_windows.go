package shell

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/raggedy/console/internal/conpty"
	"github.com/raggedy/console/internal/pager"
)

// terminal is the one a shell and its commands run in: a console of Windows'.
type terminal struct {
	*conpty.Console
	keeper *keeper
	posix  *posix  // what the shell is on, or nil
	theirs channel // for one on a posix
}

func (t *terminal) Close() error {
	if t.Console == nil {
		return nil
	}
	return errors.Join(t.Console.Close(), t.keeper.ask.Close(), t.keeper.told.Close())
}

func (t *terminal) setSize(cols, rows uint16) error { return t.Resize(cols, rows) }

// interrupt is ^C, which the console makes an event for all that runs in it, or
// a key. MSYS2's runtime, and Cygwin's, may not see to a key until a program reads the
// console: there the keeper has it signaled, but not with Git's, which does.
func (t *terminal) interrupt() error {
	if t.posix != nil && !t.posix.git {
		if seen, err := t.keeper.tell("interrupt"); err == nil && seen.signals() {
			return nil
		}
	}
	_, err := io.WriteString(t, "\x03")
	return err
}

// suspend does nothing: Windows has no stopped programs.
func (t *terminal) suspend() error { return nil }

// keeper is ours to ask about the console: a program of ours in it, as what goes on
// in a console is only for those to know (see KeeperMain).
type keeper struct {
	mu        sync.Mutex // held to ask, till it's told
	ask, told *os.File
	answers   *json.Decoder
	theirs    []*os.File // its ends, until it has started
}

// open makes the pipes to it.
func (k *keeper) open() error {
	ask, k1, err1 := os.Pipe()
	told, k2, err2 := os.Pipe()
	k.ask, k.told, k.theirs = k1, told, []*os.File{ask, k2}
	k.answers = json.NewDecoder(told)
	return errors.Join(err1, err2)
}

// tell has it do something, and returns what it saw then.
func (k *keeper) tell(what string) (sight, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	var seen sight
	if _, err := io.WriteString(k.ask, what+"\n"); err != nil {
		return seen, err
	}
	err := k.answers.Decode(&seen)
	return seen, err
}

// openChannel opens the console and the pipe for stderr. Those for requests and
// responses are as the shell can have them: one pipe, if it's on a posix, whose files
// here only stand for others (see command), or by name (pipePaths).
func (s *Shell) openChannel(opts Options) (channel, error) {
	var ch channel
	var err error
	if s.terminal.Console, err = conpty.Open(opts.Cols, opts.Rows); err != nil {
		return ch, err
	}
	var errs [5]error
	s.terminal.keeper = &keeper{}
	errs[0] = s.terminal.keeper.open()
	s.stderr, ch.stderr, errs[1] = os.Pipe()
	// As its end isn't ours, nothing else ends its output.
	s.kept = append(s.kept, closer(s.terminal.End))
	if s.terminal.posix = posixOf(opts.Shell); s.terminal.posix != nil {
		ch.requests, errs[2] = s.onePipe()
		ch.responses, errs[3] = os.Open(os.DevNull)
		ch.tty, errs[4] = os.Open(os.DevNull)
		s.terminal.theirs = ch
	}
	return ch, errors.Join(errs[:]...)
}

// closer is what's done as something closes.
type closer func()

func (c closer) Close() error { c(); return nil }

// pipePaths are the names of the shell's pipes, or on a posix, its fds.
func (s *Shell) pipePaths(cmd *exec.Cmd, l launch) (requests, responses string, err error) {
	if s.terminal.posix != nil {
		cmd.ExtraFiles = []*os.File{l.responses, l.requests}
		return "/dev/fd/4", "/dev/fd/3", nil
	}
	var err1, err2 error
	requests, s.requests, err1 = newRequests()
	responses, s.responses, err2 = newResponses()
	s.kept = append(s.kept, closer(func() { connectTo(responses) }))
	return requests, responses, errors.Join(err1, err2)
}

// start starts the shell, by the keeper, whose status is the shell's.
func (s *Shell) start(cmd *exec.Cmd) (*os.Process, error) {
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	k := s.terminal.keeper
	if p := s.terminal.posix; p != nil {
		cmd = p.command(cmd, s.terminal.theirs)
	}
	files := append(k.theirs, cmd.Stderr.(*os.File))
	if in := cmd.Stdin.(*os.File); in != nil {
		files = append(files, in)
	}
	defer func() {
		for _, f := range k.theirs {
			f.Close()
		}
	}()
	args := []string{keeperName, fmt.Sprint(len(files))}
	for _, f := range files {
		args = append(args, fmt.Sprint(f.Fd()))
	}
	args = append(append(args, cmd.Path), cmd.Args[1:]...)
	return s.terminal.Start(self, args, cmd.Env, cmd.Dir, files...)
}

// hangup closes the console, which ends all that runs in it.
func (s *Shell) hangup() { s.terminal.End() }

// runs reports whether a program may be run, which goes by its name.
func runs(string) bool { return true }

// saveModes has the keeper save what the shell's startup files have done to the
// console. PowerShell puts back its modes by itself.
func (s *Shell) saveModes() {
	sh := ""
	if p := s.terminal.posix; p != nil {
		sh = filepath.Join(p.bin, "sh.exe")
	}
	s.terminal.keeper.tell("save " + sh)
}

// resetModes has each command start with the console's modes as they were, and
// with nothing typed.
func (s *Shell) resetModes() { s.terminal.keeper.tell("reset") }

// takeUnread takes what a command that's ended has left unread, and can't say what
// that was.
func (s *Shell) takeUnread() string {
	s.terminal.Forget()
	return ""
}

// typeKeys types data to command id's console. A program that reads lines there has
// the console edit and show them, where here the UI does both (see linemode_unix.go):
// so what it shows is left out. Called with ptyMu held.
func (s *Shell) typeKeys(id int, data string) error {
	seen, err := s.terminal.keeper.tell("type")
	if data == "\x03" {
		return s.terminal.interrupt()
	}
	if err != nil || seen.Modes&windows.ENABLE_LINE_INPUT == 0 {
		_, err := io.WriteString(&s.terminal, data)
		return err
	}
	// ^D, at the start of a line, is the end of input, which is ^Z here.
	end := "\x1a\r"
	if seen.Posix {
		end = "\x04"
	}
	data = strings.NewReplacer("\r\n", "\r", "\n", "\r", "\x04", end).Replace(data)
	if seen.Modes&windows.ENABLE_ECHO_INPUT == 0 {
		_, err := io.WriteString(&s.terminal, data)
		return err
	}
	s.emit(Output{ID: id, Stream: "stdin", Data: strings.NewReplacer("\r", "\r\n", "\x1a\r", "", "\x04", "").Replace(data)})
	pid, _ := s.foreground()
	for line := range strings.Lines(strings.ReplaceAll(data, "\r", "\n")) {
		if text, ok := strings.CutSuffix(line, "\n"); ok && pid != 0 {
			remember(pid, text)
		}
	}
	return s.terminal.TypeLines(data)
}

func (s *Shell) typeInterrupt() error { return s.terminal.interrupt() }

// haltGroup ends command id, whose program is pid, or 0 if it's the shell's own: by
// ^C first, and then by ending the programs in the console, but for the shell.
func (s *Shell) haltGroup(id, pid, rung int) {
	if rung == 0 || pid == 0 {
		s.interrupt(id)
		return
	}
	seen, err := s.terminal.keeper.tell("look")
	if err != nil {
		return
	}
	for _, p := range seen.Programs {
		if p, err := os.FindProcess(p.PID); err == nil {
			p.Kill()
			p.Release()
		}
	}
}

// foreground returns the program that the running command waits for, as far as can
// be told, or 0 if it's the shell's own: the first of those in its console.
func (s *Shell) foreground() (int, bool) {
	seen, err := s.terminal.keeper.tell("look")
	if err != nil {
		return 0, false
	}
	if len(seen.Programs) == 0 {
		return 0, true
	}
	return seen.Programs[0].PID, true
}

// modeNow is how the console has programs read their input.
func (w *watcher) modeNow(int) (Mode, bool) {
	seen, err := w.s.terminal.keeper.tell("look")
	if err != nil {
		return Mode{}, false
	}
	line := seen.Modes&windows.ENABLE_LINE_INPUT != 0
	return Mode{Echo: seen.Modes&windows.ENABLE_ECHO_INPUT != 0, Canonical: line, Waiting: line && seen.Reading}, true
}

// inReadline: no program here reads lines in readline that we'd know of.
func (s *Shell) inReadline() bool { return false }

func (s *Shell) quitPager(pid int) { pager.Quit(pid) }

// processName is a program's name, without its .exe.
func processName(pid int) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	name := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(h, 0, &name[0], &size) != nil {
		return ""
	}
	return programName(windows.UTF16ToString(name[:size]))
}

// processEnv isn't to be had.
func processEnv(int) ([]string, error) { return nil, errors.ErrUnsupported }

// onePipe is a pipe for both requests and responses, and returns the shell's end.
func (s *Shell) onePipe() (*os.File, error) {
	path, ours, err := newPipe(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED) // to read and write at once
	if err != nil {
		return nil, err
	}
	s.requests, s.responses = ours, ours
	return os.OpenFile(path, os.O_RDWR, 0)
}

// The shell's own pipes have names, for it to open them by, and not what it runs:
// that would have copies of any given it by handle.

// newPipe makes one, which we read from, or write to.
func newPipe(access uint32) (string, *os.File, error) {
	path := `\\.\pipe\raggedy-console-` + rand.Text()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", nil, err
	}
	h, err := windows.CreateNamedPipe(name, access|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 65536, 65536, 0, nil)
	if err != nil {
		return "", nil, os.NewSyscallError("CreateNamedPipe", err)
	}
	return path, os.NewFile(uintptr(h), path), nil
}

// connected waits for the other end of a pipe to be opened.
func connected(pipe *os.File) error {
	err := windows.ConnectNamedPipe(windows.Handle(pipe.Fd()), nil)
	if err == windows.ERROR_PIPE_CONNECTED {
		return nil
	}
	return err
}

// connectTo opens a pipe's other end, if it hasn't been, and closes it: for one that
// waits for it.
func connectTo(path string) {
	if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		f.Close()
	}
}

// responsePipe is responses, from when the shell opens its end.
type responsePipe struct {
	*os.File
	connect func() error // once
}

func newResponses() (string, io.ReadCloser, error) {
	path, f, err := newPipe(windows.PIPE_ACCESS_INBOUND)
	if err != nil {
		return "", nil, err
	}
	return path, &responsePipe{f, sync.OnceValue(func() error { return connected(f) })}, nil
}

func (p *responsePipe) Read(b []byte) (int, error) {
	if err := p.connect(); err != nil {
		return 0, err
	}
	return p.File.Read(b)
}

// requestPipe is requests, which may be made before the shell opens its end.
type requestPipe struct {
	path   string
	mu     sync.Mutex
	closed bool
	queue  chan []byte
}

func newRequests() (string, io.WriteCloser, error) {
	path, f, err := newPipe(windows.PIPE_ACCESS_OUTBOUND)
	if err != nil {
		return "", nil, err
	}
	p := &requestPipe{path: path, queue: make(chan []byte, 64)}
	go func() {
		defer f.Close()
		err := connected(f)
		for b := range p.queue {
			if err == nil {
				_, err = f.Write(b)
			}
		}
	}()
	return path, p, nil
}

func (p *requestPipe) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, os.ErrClosed
	}
	select {
	case p.queue <- append([]byte(nil), b...):
		return len(b), nil
	case <-time.After(5 * time.Second):
		return 0, os.ErrDeadlineExceeded
	}
}

// Close ends the requests, once the shell has read those there are.
func (p *requestPipe) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.queue)
	}
	return nil
}
