package conhost

import (
	"os"
	"os/exec"
	"sync"

	"github.com/raggedy/console/internal/posix"
	"github.com/raggedy/console/internal/wincon"
)

// A Terminal is a console as package terminal has them.
type Terminal struct {
	wincon.Terminal
	host   *host
	asking sync.Mutex // held to ask watch
	watch  *wincon.Watch
	hangup func() // once
}

// Open makes one, for a shell that's on a posix, or nil.
func Open(cols, rows uint16, on *posix.Posix) (*Terminal, error) {
	h, err := newHost(cols, rows)
	if err != nil {
		return nil, err
	}
	t := &Terminal{host: h, watch: &wincon.Watch{Console: h, Posix: on}, hangup: sync.OnceFunc(func() { go h.hangup() })}
	t.Terminal = wincon.Terminal{Ask: t.ask, Typist: h, Posix: on}
	return t, nil
}

func (t *Terminal) ask(what string) (wincon.Sight, error) {
	t.asking.Lock()
	defer t.asking.Unlock()
	return t.watch.Do(what), nil
}

// Start starts the shell.
func (t *Terminal) Start(shell *exec.Cmd) (*os.Process, error) {
	if shell.Err != nil {
		return nil, shell.Err
	}
	in, _ := shell.Stdin.(*os.File)
	stderr, _ := shell.Stderr.(*os.File)
	p, err := t.host.start(shell, in, nil, stderr)
	if err == nil {
		t.watch.Shell = p.Pid
	}
	return p, err
}

func (t *Terminal) Read(p []byte) (int, error)  { return t.host.Read(p) }
func (t *Terminal) Write(p []byte) (int, error) { return t.host.Write(p) }
func (t *Terminal) Unread() string              { return t.host.unread() }

func (t *Terminal) Resize(cols, rows uint16) error {
	t.host.resize(cols, rows)
	return nil
}

// Hangup ends all that runs in it, as closing a console's window does, and then its
// output.
func (t *Terminal) Hangup() { t.hangup() }

func (t *Terminal) Close() error {
	t.Hangup()
	t.host.end()
	return nil
}
