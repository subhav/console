package wincon

import (
	"io"
	"os"
	"slices"

	"github.com/raggedy/console/internal/posix"
	"github.com/raggedy/console/internal/terminal"
)

// Terminal is the part of a terminal.Terminal that's the same whichever has the console.
type Terminal struct {
	// Ask has the console's Watch do something.
	Ask    func(what string) (Sight, error)
	Typist Typist
	Posix  *posix.Posix // what its shell is on, or nil
	Echoes bool         // whether the console shows lines as Windows' programs read them
}

// A Typist is who types.
type Typist interface {
	io.Writer                    // as a terminal sends keys
	TypeLines(text string) error // leaving out of the output what's shown of them
}

// Look is what's seen. In front is the first of the programs that run there, which the
// command waits for, as far as can be told.
func (t *Terminal) Look() (terminal.State, error) {
	seen, err := t.Ask(look)
	return seen.State, err
}

func (t *Terminal) Runs(pid int) bool {
	seen, err := t.Ask(look)
	return err == nil && slices.Contains(seen.Programs, pid)
}

// Input is what typing text comes to. A program that reads lines has its terminal edit
// and show them, where here the UI does both.
func (t *Terminal) Input(text string) terminal.Input {
	if text == "\x03" { // for the console to make a signal or a key
		return terminal.Input{Signal: terminal.Interrupt}
	}
	seen, err := t.Ask(typing)
	if err != nil {
		return terminal.Input{Text: text}
	}
	return inputOf(text, seen, t.Echoes || seen.Posix)
}

// Type types it.
func (t *Terminal) Type(in terminal.Input) error {
	if in.Echoed {
		return t.Typist.TypeLines(in.Text)
	}
	_, err := io.WriteString(t.Typist, in.Text)
	return err
}

// Signal is for ^C, which the console makes an event for all that runs in it, or a key.
// MSYS2's runtime, and Cygwin's, may not see to a key until a program reads the console:
// there it's had signaled. Git's does, unless its stty has just run, so that isn't asked.
// Windows has no stopped programs.
func (t *Terminal) Signal(sig terminal.Signal) error {
	if sig != terminal.Interrupt {
		return nil
	}
	if t.Posix != nil && !t.Posix.Git {
		if seen, err := t.Ask(interrupt); err == nil && seen.Signals {
			return nil
		}
	}
	_, err := io.WriteString(t.Typist, "\x03")
	return err
}

// Kill ends the programs in the console, but for the shell, or for ^C, asks them to.
func (t *Terminal) Kill(_ int, sig terminal.Signal) {
	if sig == terminal.Interrupt {
		t.Signal(sig)
		return
	}
	seen, err := t.Ask(look)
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

// Save saves the modes. PowerShell puts back its own by itself.
func (t *Terminal) Save(bool) { t.Ask(save) }

// Reset puts them back, and drops what's typed.
func (t *Terminal) Reset() { t.Ask(reset) }
