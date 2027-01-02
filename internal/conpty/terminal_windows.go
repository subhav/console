package conpty

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"sync"

	"github.com/raggedy/console/internal/posix"
	"github.com/raggedy/console/internal/terminal"
)

// A Terminal is a console as package terminal has them: with a keeper in it, to ask
// about it.
type Terminal struct {
	*Console
	keeper *keeper
	posix  *posix.Posix // what its shell is on, or nil
}

// Open makes one, for a shell that's on a posix, or nil.
func Open(cols, rows uint16, on *posix.Posix) (*Terminal, error) {
	c, err := OpenConsole(cols, rows)
	if err != nil {
		return nil, err
	}
	t := &Terminal{Console: c, keeper: &keeper{}, posix: on}
	if err := t.keeper.open(); err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

func (t *Terminal) Close() error {
	return errors.Join(t.Console.Close(), t.keeper.ask.Close(), t.keeper.told.Close())
}

// Start starts the shell, by the keeper, whose status is the shell's.
func (t *Terminal) Start(shell *exec.Cmd) (*os.Process, error) {
	if shell.Err != nil {
		return nil, shell.Err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	defer func() {
		for _, f := range t.keeper.theirs {
			f.Close()
		}
	}()
	files := append(t.keeper.theirs, shell.Stderr.(*os.File))
	if in, _ := shell.Stdin.(*os.File); in != nil {
		files = append(files, in)
	}
	args := []string{keeperName, fmt.Sprint(len(files))}
	for _, f := range files {
		args = append(args, fmt.Sprint(f.Fd()))
	}
	args = append(append(args, shell.Path), shell.Args[1:]...)
	return t.Console.Start(self, args, shell.Env, shell.Dir, files...)
}

// Look is what the keeper sees. In front is the first of the programs that run there,
// which the command waits for, as far as can be told.
func (t *Terminal) Look() (terminal.State, error) {
	seen, err := t.keeper.tell("look")
	return seen.State, err
}

func (t *Terminal) Runs(pid int) bool {
	seen, err := t.keeper.tell("look")
	return err == nil && slices.Contains(seen.Programs, pid)
}

// Input is what typing text comes to. A program that reads lines has the console edit
// and show them, where here the UI does both: so what it shows is left out.
func (t *Terminal) Input(text string) terminal.Input {
	seen, err := t.keeper.tell("type")
	switch {
	case err != nil:
		return terminal.Input{Text: text}
	case text == "\x03" && seen.Signals:
		return terminal.Input{Signal: terminal.Interrupt}
	}
	return inputOf(text, seen)
}

// Type types it.
func (t *Terminal) Type(in terminal.Input) error {
	if in.Echoed {
		return t.TypeLines(in.Text)
	}
	_, err := io.WriteString(t, in.Text)
	return err
}

// Unread drops what a command that's ended has left unread, and can't say what that
// was.
func (t *Terminal) Unread() string {
	t.Forget()
	return ""
}

// Signal is for ^C, which the console makes an event for all that runs in it, or a key.
// MSYS2's runtime, and Cygwin's, may not see to a key until a program reads the console:
// there the keeper has it signaled, but not with Git's, which does. Windows has no
// stopped programs.
func (t *Terminal) Signal(sig terminal.Signal) error {
	if sig != terminal.Interrupt {
		return nil
	}
	if t.posix != nil && !t.posix.Git {
		if seen, err := t.keeper.tell("interrupt"); err == nil && seen.Signals {
			return nil
		}
	}
	_, err := io.WriteString(t, "\x03")
	return err
}

// Kill ends the programs in the console, but for the shell, or for ^C, asks them to.
func (t *Terminal) Kill(_ int, sig terminal.Signal) {
	if sig == terminal.Interrupt {
		t.Signal(sig)
		return
	}
	seen, err := t.keeper.tell("look")
	if err != nil {
		return
	}
	for _, pid := range seen.Programs {
		if p, err := os.FindProcess(pid); err == nil {
			p.Kill()
			p.Release()
		}
	}
}

// Hangup closes the console, which ends all that runs in it.
func (t *Terminal) Hangup() { t.End() }

// Save has the keeper save the modes. PowerShell puts back its own by itself.
func (t *Terminal) Save(bool) { t.keeper.tell("save") }

// Reset has it put them back, and drop what's typed.
func (t *Terminal) Reset() { t.keeper.tell("reset") }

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
