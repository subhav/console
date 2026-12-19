package shell

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/raggedy/console/internal/readline"
	"golang.org/x/sys/unix"
)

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
