package shell

import (
	"time"
)

// poll watches the running command's terminal: its foreground process group,
// which says which pipeline of the command is running.
//
// Polling is crude, but Unix has no notification for it. It's done only
// while a command runs: between commands there's nothing to watch, and a
// timer waking the CPU ten times a second for nothing costs battery.
func (s *Shell) poll() {
	const every = 100 * time.Millisecond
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
		s.mu.Unlock()
		if s.checkStarted(id) == nil {
			s.watcher.look(id)
		}
	}
}

// watcher is what was last seen of the terminal.
type watcher struct {
	s   *Shell
	job Job // the last
}

// look looks at command id's terminal, and sends what changed.
func (w *watcher) look(id int) {
	pgid, ok := w.s.foreground()
	if !ok {
		return
	}
	job := Job{ID: id, Pgid: pgid}
	if pgid != 0 {
		// Looked up each time: until it's started its program, a process
		// has the shell's name.
		job.Name = processName(pgid)
	}
	ended := job.Name == "" && pgid == w.job.Pgid && id == w.job.ID
	if job != w.job && !ended {
		w.job = job
		w.s.emit(job)
	}
}
