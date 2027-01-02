package shell

import (
	"os"
	"os/exec"
)

// pipePaths are paths by which cmd, a shell, can open its pipes: as fds 3 for
// responses and 4 for requests. What the shell runs inherits them, but for what
// it closes them for.
func (s *Shell) pipePaths(cmd *exec.Cmd, l launch) (requests, responses string, err error) {
	cmd.ExtraFiles = []*os.File{l.responses, l.requests}
	return "/dev/fd/4", "/dev/fd/3", nil
}
