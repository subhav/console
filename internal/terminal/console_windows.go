package terminal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"sync"

	"golang.org/x/sys/windows"

	"github.com/raggedy/console/internal/process"
	"github.com/raggedy/console/internal/terminal/conhost"
	"github.com/raggedy/console/internal/terminal/msys"
)

// A consoleTerminal is a console that we serve. It tells what a command runs from what
// the shell does, and the modes of MSYS2's programs from the console's.
type consoleTerminal struct {
	*conhost.Host
	shell int           // the process
	msys  *msys.Install // that it's from, or nil

	mu     sync.Mutex // guards the rest, and is held to ask stty
	stty   *stty      // for a shell that is
	ours   []int      // other processes of the shell's, and ours
	before []int      // what ran in the console as the command began
}

func open(cols, rows uint16) (Terminal, *os.File, error) {
	h, err := conhost.Open(cols, rows)
	if err != nil {
		return nil, nil, err
	}
	return &consoleTerminal{Host: h}, nil, nil
}

// Start starts the shell. What of its files aren't files is the console.
func (t *consoleTerminal) Start(shell *exec.Cmd) (*os.Process, error) {
	t.msys = msys.Of(shell.Path)
	p, err := t.Host.Start(shell)
	if err == nil {
		t.shell = p.Pid
	}
	return p, err
}

// Look is what's seen. In front is the first of the programs that run there, which the
// command waits for, as far as can be told.
func (t *consoleTerminal) Look() (State, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.see().State, nil
}

// sight is what's seen of a console.
type sight struct {
	State
	programs []int // running in it, but for the shell's own, first to last
	msys     bool  // whether the modes are those of a program of MSYS2's
}

// see looks at the console. t.mu is held.
func (t *consoleTerminal) see() sight {
	mode := t.Mode()
	s := sight{State: State{
		Echo:    mode&windows.ENABLE_ECHO_INPUT != 0,
		Lines:   mode&windows.ENABLE_LINE_INPUT != 0,
		Signals: mode&windows.ENABLE_PROCESSED_INPUT != 0,
	}}
	s.Reading = s.Lines && t.Reading()
	// MSYS2 has the console send it all as keys, but while Windows' programs run, and
	// for a moment as its own do, stty too: unless one waits for a line, they're those
	// it had.
	switch {
	case t.stty == nil || s.Reading:
	case s.Lines:
		s.State, s.msys = t.stty.last, true
	case mode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0:
		s.State, s.msys = t.stty.lately(), true
	}
	for _, pid := range t.Programs() {
		if pid != t.shell && !slices.Contains(t.ours, pid) {
			s.programs = append(s.programs, pid)
		}
	}
	if len(s.programs) > 0 {
		s.Front = s.programs[0]
	}
	return s
}

func (t *consoleTerminal) Runs(pid int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Contains(t.see().programs, pid)
}

// Input is what typing text comes to. A program that reads lines has its terminal edit
// and show them, where here the UI does both.
func (t *consoleTerminal) Input(text string) Input {
	if text == "\x03" { // for the console to make a signal or a key
		return Input{Signal: Interrupt}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stty != nil && t.stty.last.Lines {
		t.stty.look() // it may be a password now; keys go as they are
	}
	return inputOf(text, t.see())
}

// Type types it. MSYS2's programs show lines themselves, which is left out of the
// output.
func (t *consoleTerminal) Type(in Input) error {
	if in.Shown != "" {
		t.mu.Lock()
		echoes := t.see().msys
		t.mu.Unlock()
		if echoes {
			t.Expect(in.Text)
		}
	}
	_, err := io.WriteString(t.Host, in.Text)
	return err
}

// Signal is for ^C, which the console makes an event for all that runs in it, or a key.
// Windows has no stopped programs.
func (t *consoleTerminal) Signal(sig Signal) error {
	if sig != Interrupt || t.signalJob() {
		return nil
	}
	_, err := io.WriteString(t.Host, "\x03")
	return err
}

// signalJob has MSYS2 signal ^C, where that's for it to do, and reports whether it was.
// Its runtime may not see to a key until one of its programs reads the console. But while
// one of Windows' runs, the console is as those have it, and makes an event of the key:
// that they can see to, where a signal of the runtime's may end them.
func (t *consoleTerminal) signalJob() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stty != nil {
		names := ""
		for _, pid := range t.see().programs {
			names += " " + process.Name(pid)
		}
		fmt.Printf("MODE %s %#x reading=%v%s\n", t.msys.Program("x"), t.Mode(), t.Reading(), names)
	}
	if t.stty == nil || t.Mode()&windows.ENABLE_PROCESSED_INPUT != 0 {
		return false
	}
	t.stty.look()
	if !t.see().Signals {
		return false
	}
	// The last job it started, or if there's none, the shell itself.
	t.stty.interrupt(slices.DeleteFunc(t.Programs(), func(pid int) bool {
		return slices.Contains(t.ours, pid) || slices.Contains(t.before, pid)
	}))
	return true
}

// Kill ends the programs in the console, but for the shell, or for ^C, asks them to.
func (t *consoleTerminal) Kill(_ int, sig Signal) {
	if sig == Interrupt {
		t.Signal(sig)
		return
	}
	t.mu.Lock()
	programs := t.see().programs
	t.mu.Unlock()
	for _, pid := range programs {
		if p, err := os.FindProcess(pid); err == nil {
			p.Kill()
			p.Release()
		}
	}
}

// Save is once the shell is ready: what runs in the console is of the shell then. Its
// modes are only MSYS2's to save, as PowerShell puts back its own by itself.
func (t *consoleTerminal) Save(bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stty != nil {
		t.stty.save()
	}
	t.ours = t.Programs()
	if t.msys == nil || t.stty != nil {
		return
	}
	if stty, pid, err := startStty(t.Host, t.msys); err == nil {
		t.stty, t.ours = stty, append(t.ours, pid)
	}
}

// Reset puts them back, and drops what's typed.
func (t *consoleTerminal) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Host.Reset()
	t.before = t.Programs()
	if t.stty != nil {
		t.stty.reset()
	}
}
