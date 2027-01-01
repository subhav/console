package shell

import (
	_ "embed"
	"os/exec"
)

//go:embed termios.pl
var termiosScript string

// gitBashDriver is the bash that Git for Windows comes with, on the MSYS2 runtime,
// which has a Unix's files and terminals on top of Windows'.
type gitBashDriver struct{ bashDriver }

// launch is bash, to serve. It can only be given three files, by Windows' way, and has
// no terminal unless one of them is the console. So requests and responses share a
// pipe, and another bash gives each its place.
func (sh *gitBashDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.bash", bashScript)
	if err != nil {
		return nil, err
	}
	if _, err := l.writeFile("termios.pl", termiosScript); err != nil {
		return nil, err
	}
	if l.requests, err = sh.s.onePipe(); err != nil {
		return nil, err
	}
	cmd := exec.Command(l.path, "--norc", "-c", `exec "$BASH" "$@" 3>&0 4>&2 2>&1`, "bash",
		"--noediting", "--rcfile", script, "-i")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.requests, l.tty, l.stderr
	env := l.serverEnv()
	if _, set := lookupEnv(env, "MSYSTEM"); !set {
		env = append(env, "MSYSTEM=MINGW64") // as Git Bash's window has it, for the PATH
	}
	cmd.Env = append(env, "CHERE_INVOKING=1") // or the system's profile goes home
	return cmd, sh.sendLine(l.nonce)
}
