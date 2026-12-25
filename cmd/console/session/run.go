package session

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// runTimeout bounds a status's command: what's slower isn't shown.
const runTimeout = 2 * time.Second

// runStatuses runs the commands of statuses that apply in dir, in s.repo,
// in the background, sending the status once they're done. What one said before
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
	for _, st := range statuses {
		if st.run == "" {
			continue
		}
		if st.vcs != "" && st.vcs != s.repo.vcs {
			delete(s.ran, st.name)
			continue
		}
		go func() {
			text := run(ctx, st.run, dir, env)
			if ctx.Err() == context.Canceled {
				return // superseded
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.ran == nil {
				s.ran = map[string]string{}
			}
			s.ran[st.name] = text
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
