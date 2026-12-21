package session

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runTimeout bounds a status's command: what's slower isn't shown.
const runTimeout = 2 * time.Second

// runStatuses runs the commands of Statuses that apply in dir, in the
// background, sending the status once they're done. What one said before
// stays shown till then; one that no longer applies goes at once. Called
// with s.mu held, as each time the shell's folder is reported; a run
// still going from the last time is stopped.
func (s *Session) runStatuses(dir string) {
	if s.cancelRuns != nil {
		s.cancelRuns()
	}
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	s.cancelRuns = cancel
	env := os.Environ()
	if path := s.vars["PATH"]; path != "" {
		env = append(env, "PATH="+path)
	}
	for _, st := range Statuses {
		if st.Run == "" {
			continue
		}
		if st.When != "" && !above(dir, st.When) {
			delete(s.ran, st.Name)
			continue
		}
		go func() {
			text := run(ctx, st.Run, dir, env)
			if ctx.Err() == context.Canceled {
				return // superseded
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.ran == nil {
				s.ran = map[string]string{}
			}
			s.ran[st.Name] = text
			s.status()
		}()
	}
}

// run runs a command with sh in dir: the first line it writes, or "" if
// it fails.
func run(ctx context.Context, command, dir string, env []string) string {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	line, _, _ := bytes.Cut(out, []byte("\n"))
	return strings.TrimSpace(string(line))
}

// above reports whether name is in dir, or a folder further up.
func above(dir, name string) bool {
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, name)); err == nil {
			return true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return false
		}
		d = parent
	}
}
