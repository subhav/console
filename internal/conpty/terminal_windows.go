package conpty

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/raggedy/console/internal/posix"
	"github.com/raggedy/console/internal/wincon"
)

// A Terminal is a console as package terminal has them: with a keeper in it, to ask
// about it.
type Terminal struct {
	*Console
	wincon.Terminal
	keeper *keeper
}

// Open makes one, for a shell that's on a posix, or nil.
func Open(cols, rows uint16, on *posix.Posix) (*Terminal, error) {
	c, err := OpenConsole(cols, rows)
	if err != nil {
		return nil, err
	}
	k := &keeper{}
	t := &Terminal{c, wincon.Terminal{Ask: k.tell, Typist: c, Posix: on, Echoes: true}, k}
	if err := k.open(); err != nil {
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

// Unread drops what a command that's ended has left unread, and can't say what that
// was.
func (t *Terminal) Unread() string {
	t.Forget()
	return ""
}

// Hangup closes the console, which ends all that runs in it.
func (t *Terminal) Hangup() { t.End() }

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
func (k *keeper) tell(what string) (wincon.Sight, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	var seen wincon.Sight
	if _, err := io.WriteString(k.ask, what+"\n"); err != nil {
		return seen, err
	}
	err := k.answers.Decode(&seen)
	return seen, err
}
