// Package terminal is what a shell and its commands run in: a Terminal, which
// Open opens: on Unix a pty, and on Windows a console, which we serve (package
// conhost).
//
// It knows nothing of shells, and what those do about what goes on in their
// terminal, they do the same on each system.
package terminal

import (
	"io"
	"os"
	"os/exec"
)

// A Terminal is one that we have the far end of: what's read from it is what
// programs write, and what's written to it reaches them as it is, as keys do.
// What a user types goes by Input and Type. Its methods may be called at once. Any may
// wait for output to be read, so hold no lock that whoever reads needs.
type Terminal interface {
	io.ReadWriteCloser
	// Resize sets its size, which its programs are told of.
	Resize(cols, rows uint16) error

	// Start starts the shell, with the terminal as its own. It's called once,
	// before what follows.
	Start(shell *exec.Cmd) (*os.Process, error)
	// Look is what's to be seen of it now.
	Look() (State, error)
	// Runs reports whether process pid is part of what's in front.
	Runs(pid int) bool

	// Input is what typing text comes to, by the modes the terminal has now.
	Input(text string) Input
	// Type types that. If it's a signal, that's for Signal.
	Type(in Input) error
	// Unread takes the input that no program has read, as far as it can be
	// told.
	Unread() string

	// Signal sends what's in front Interrupt, Quit or Suspend, as a key does.
	Signal(sig Signal) error
	// Kill sends any signal to front, a State's, or if that's 0, to all that
	// runs in the terminal but the shell.
	Kill(front int, sig Signal)
	// Hangup tells all that runs in it, the shell too, that it's gone.
	Hangup()

	// Save has the modes it has now be those for Reset to put back. If a line
	// editor has it, they're those the editor's commands would have.
	Save(editing bool)
	// Reset puts back the modes saved, whatever a command did to them.
	Reset()
}

// Open opens one. Its programs have it as tty, which the shell is to be started
// with, or on Windows, where that's nil, by Start.
func Open(cols, rows uint16) (t Terminal, tty *os.File, err error) { return open(cols, rows) }

// State is what's seen of a terminal: what runs in front, and how that reads.
type State struct {
	// Front is the job in front, by the process that leads it, or 0 if that's
	// the shell itself.
	Front int
	// Echo is for it to show what's typed, and Lines for it to hand programs
	// whole lines, rather than keys.
	Echo, Lines bool
	// Signals is for ^C to be one, and not a key.
	Signals bool
	// Readline: these are the modes that readline has as it reads a line.
	Readline bool
	// Reading: a program waits to read, as far as it can be told.
	Reading bool
}

// Input is typed text, as the modes of a terminal have it.
type Input struct {
	Text  string   // that programs are to read
	Shown string   // what the terminal would show of it
	Lines []string // the whole lines in it, if a program reads them and they're shown
	// Signal is what it is instead, if it's the key for one.
	Signal Signal
}

// Signal is one that ends or stops programs.
type Signal int

const (
	Interrupt Signal = 1 + iota // ^C
	Quit                        // ^\
	Suspend                     // ^Z
	Terminate
	Kill
)
