package shell

import (
	"sync"
	"time"

	"github.com/raggedy/console/internal/process"
	"github.com/raggedy/console/internal/readline"
	"github.com/raggedy/console/internal/terminal"
)

// poll watches the running command's terminal: its modes, and its
// foreground process group.
//
// A program that turns off echo but keeps line editing on is almost always
// asking for a password; one that turns off canonical mode is reading keys
// itself. The foreground group says which pipeline of a command is running.
//
// Polling is crude, but Unix has no notification for either. It's done only
// while a command runs: between commands there's nothing to watch, and a
// timer waking the CPU ten times a second for nothing costs battery. As a
// program takes the full screen, readOutput looks too, without waiting; and
// it's looked at soon after output or input, as a program that prompts then
// reads, and one that's given a line goes on.
func (s *Shell) poll() {
	const every = 100 * time.Millisecond
	const soon = 10 * time.Millisecond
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
		case <-s.stirred:
			time.Sleep(soon)
		}
		s.mu.Lock()
		id := s.running
		s.mu.Unlock()
		// Only a command's: between commands, fish's line editor has the
		// terminal in raw mode.
		if s.checkStarted(id) == nil {
			s.watcher.look(id)
		}
	}
}

// stir has poll look at the terminal soon.
func (s *Shell) stir() {
	select {
	case s.stirred <- struct{}{}:
	default: // it's about to
	}
}

// watcher is what was last seen of the terminal.
type watcher struct {
	s    *Shell
	mu   sync.Mutex // guards the rest, and the order of what's sent
	mode Mode       // the last
	job  Job        // the last

	// Whether the program leading process group pgid had readline loaded,
	// looked up at lookedAt.
	pgid     int
	readline bool
	lookedAt time.Time
}

// look looks at command id's terminal, and sends what changed.
func (w *watcher) look(id int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	at, err := w.s.terminal.Look()
	if err != nil {
		return
	}
	w.lookAtMode(w.s.driver.modeOf(w.modeOf(id, at), at))
	pgid := at.Front
	job := Job{ID: id, Pgid: pgid}
	if pgid != 0 {
		// Looked up each time: until it's started its program, a process
		// has the shell's name.
		job.Name = process.Name(pgid)
	}
	ended := job.Name == "" && pgid == w.job.Pgid && id == w.job.ID
	if job != w.job && !ended {
		w.job = job
		w.s.emit(job)
	}
}

// modeOf is how command id's program reads its input, by what's seen of its
// terminal.
func (w *watcher) modeOf(id int, at terminal.State) Mode {
	e := Mode{
		ID:         id,
		Echo:       at.Echo,
		Canonical:  at.Lines,
		LineEditor: at.Readline && at.Front != 0 && w.usesReadline(at.Front),
	}
	// Readline has its modes set only while it reads a line.
	e.Waiting = e.LineEditor || e.Canonical && at.Reading
	return e
}

func (w *watcher) lookAtMode(e Mode) {
	w.s.setLineEditor(e.ID, e.LineEditor)
	last := w.mode
	if e.ID != last.ID {
		last = Mode{ID: e.ID, Echo: true, Canonical: true} // as a command's terminal starts
	}
	w.mode = e
	if e != last {
		w.s.emit(e)
	}
}

// usesReadline reports whether the program leading process group pgid, whose
// terminal has readline's modes, has it loaded too. Mistaking a program that
// reads keys for one in readline would break it, where the other way round
// it only gets keys as typed, so both must hold. It looks again at most
// every second, as that takes reading /proc: but it does, as Python's own
// line editor loads its curses, which tells it apart, late.
func (w *watcher) usesReadline(pgid int) bool {
	if pgid != w.pgid || time.Since(w.lookedAt) > time.Second {
		w.pgid, w.lookedAt, w.readline = pgid, time.Now(), readline.InUse(pgid)
	}
	return w.readline
}
