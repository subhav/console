package wincon

import (
	"os"
	"slices"

	"golang.org/x/sys/windows"

	"github.com/raggedy/console/internal/posix"
	"github.com/raggedy/console/internal/terminal"
)

// A Console is one as what's in it, or serves it, knows it.
type Console interface {
	Mode() uint32    // for its input
	Programs() []int // in it, first to last
	Reading() bool   // whether any waits for a line
	// Run starts a program with the console as its stderr.
	Run(program string, args []string, stdin, stdout *os.File) (pid int, err error)
	// Reset puts back its first modes, and drops what was typed.
	Reset()
}

// A Watch watches a shell's console: it tells what a command runs from what the shell
// does, and the modes of a posix's programs from the console's.
type Watch struct {
	Console
	Shell int          // the process
	Posix *posix.Posix // that it's on, or nil

	modes  *posix.Modes // for a shell that is
	ours   []int        // other processes of the shell's, and ours
	before []int        // what ran in the console as the command began
}

// What a Watch does.
const (
	look      = "look"
	typing    = "type"      // is about to be done
	interrupt = "interrupt" // the command, if that's for a posix to do
	save      = "save"      // the modes
	reset     = "reset"     // them
)

// Do does one of those, and returns what it then sees.
func (w *Watch) Do(what string) Sight {
	switch {
	case what == save:
		w.save()
	case what == reset:
		w.Reset()
		w.before = w.Programs()
		if w.modes != nil {
			w.modes.Reset()
		}
	case w.modes == nil:
	case what == interrupt, what == typing && w.modes.Last().Lines:
		w.modes.Look() // it may be a password now; keys go as they are
	}
	seen := w.look()
	if what == interrupt && w.modes != nil && seen.Signals {
		// The last job it started, or if there's none, the shell itself.
		w.modes.Interrupt(slices.DeleteFunc(w.Programs(), func(pid int) bool {
			return slices.Contains(w.ours, pid) || slices.Contains(w.before, pid)
		}))
	}
	return seen
}

// save is once the shell is ready: what runs in the console is of the shell then.
func (w *Watch) save() {
	if w.modes != nil {
		w.modes.Save()
	}
	w.ours = w.Programs()
	if w.Posix == nil || w.modes != nil {
		return
	}
	if modes, pid, err := w.Posix.StartModes(w.Run); err == nil {
		w.modes, w.ours = modes, append(w.ours, pid)
	}
}

func (w *Watch) look() Sight {
	mode := w.Mode()
	s := Sight{State: terminal.State{
		Echo:    mode&windows.ENABLE_ECHO_INPUT != 0,
		Lines:   mode&windows.ENABLE_LINE_INPUT != 0,
		Signals: mode&windows.ENABLE_PROCESSED_INPUT != 0,
	}}
	s.Reading = s.Lines && w.Reading()
	// A posix has the console send it all as keys, but while Windows' programs run, and
	// for a moment as its own do, stty too: unless one waits for a line, they're those
	// it had.
	switch {
	case w.modes == nil || s.Reading:
	case s.Lines:
		s.State, s.Posix = w.modes.Last(), true
	case mode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0:
		s.State, s.Posix = w.modes.Lately(), true
	}
	for _, pid := range w.Programs() {
		if pid != w.Shell && !slices.Contains(w.ours, pid) {
			s.Programs = append(s.Programs, pid)
		}
	}
	if len(s.Programs) > 0 {
		s.Front = s.Programs[0]
	}
	return s
}
