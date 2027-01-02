package shell

import (
	"fmt"
	"os"
	"os/exec"
)

// pipePaths are paths by which cmd, a shell, can open its pipes: this
// process's, so what the shell runs, some as another user or in a sandbox,
// doesn't inherit them. Its script closes fds 3 and 4 for what it runs, as
// they're the pipes on other systems: here they're /dev/null.
func (s *Shell) pipePaths(cmd *exec.Cmd, l launch) (requests, responses string, err error) {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return "", "", err
	}
	cmd.ExtraFiles = []*os.File{null, null}
	if requests, err = s.keep(l.requests); err != nil {
		return "", "", err
	}
	responses, err = s.keep(l.responses)
	return requests, responses, err
}

// keep keeps a pipe open here, as the shell may only have it open while it uses
// it, and returns a path to it.
func (s *Shell) keep(pipe *os.File) (path string, err error) {
	kept, err := dupFile(pipe)
	if err != nil {
		return "", err
	}
	s.kept = append(s.kept, kept)
	return fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), kept.Fd()), nil
}
