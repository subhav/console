//go:build unix

package pty

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raggedy/console/internal/terminal"
)

// run runs a script in a terminal of its own, as its shell, and returns what it
// has written, as it does.
func run(t *testing.T, script string) (*Terminal, func(want string)) {
	t.Helper()
	term, tty, err := Open(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", script)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	process, err := term.Start(cmd)
	tty.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		term.Hangup()
		process.Wait()
		term.Close()
	})
	chunks := make(chan string, 100)
	go func() {
		defer close(chunks)
		for buf := make([]byte, 4096); ; {
			n, err := term.Read(buf)
			if err != nil {
				return
			}
			chunks <- string(buf[:n])
		}
	}()
	said := ""
	return term, func(want string) {
		t.Helper()
		limit := time.After(5 * time.Second)
		for !strings.Contains(said, want) {
			select {
			case chunk, ok := <-chunks:
				if said += chunk; !ok {
					t.Fatalf("it ended, having written %q, not %q", said, want)
				}
			case <-limit:
				t.Fatalf("it wrote %q, not %q", said, want)
			}
		}
	}
}

// seen waits for a state of the terminal.
func seen(t *testing.T, term *Terminal, what string, ok func(terminal.State) bool) terminal.State {
	t.Helper()
	var at terminal.State
	for range 100 {
		var err error
		if at, err = term.Look(); err == nil && ok(at) {
			return at
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("not %s: %+v", what, at)
	return at
}

func reads(at terminal.State) bool { return at.Reading }

// A line is the program's to read, and ours to show; a password, only the
// first.
func TestInput(t *testing.T) {
	term, wrote := run(t, `read a; echo "[$a]"; read -s b; echo "[$b]"; sleep 9`)
	at := seen(t, term, "reading", reads)
	if !at.Echo || !at.Lines || !at.Signals || at.Front != 0 {
		t.Errorf("as it reads a line: %+v", at)
	}
	in := term.Input("one\n")
	if in.Text != "one\n" || in.Shown != "one\r\n" || !slices.Equal(in.Lines, []string{"one"}) {
		t.Errorf("a line: %+v", in)
	}
	term.Type(in)
	wrote("[one]")
	seen(t, term, "reading a password", func(at terminal.State) bool { return at.Reading && !at.Echo && at.Lines })
	if in = term.Input("two\n"); in.Text != "two\n" || in.Shown != "" || in.Lines != nil {
		t.Errorf("a password: %+v", in)
	}
	term.Type(in)
	wrote("[two]")
	if in := term.Input("\x03"); in.Signal != terminal.Interrupt || in.Text != "" {
		t.Errorf("^C: %+v", in)
	}
}

// With job control, a command is in front of its shell, and signals are for it.
func TestFront(t *testing.T) {
	term, wrote := run(t, `set -m; bash -c 'trap "echo caught; exit" INT; echo ready; while :; do sleep 0.05; done'; sleep 99; echo "ended $?"; read`)
	wrote("ready")
	isFront := func(at terminal.State) bool { return at.Front != 0 }
	first := seen(t, term, "a command", isFront).Front
	if !term.Runs(first) || term.Runs(os.Getpid()) || term.Runs(term.shell) {
		t.Error("what runs isn't the command")
	}
	term.Signal(terminal.Interrupt)
	wrote("caught")
	second := seen(t, term, "the next", func(at terminal.State) bool { return isFront(at) && at.Front != first }).Front
	term.Kill(second, terminal.Kill)
	wrote("ended 137")
	seen(t, term, "the shell", func(at terminal.State) bool { return at.Front == 0 && at.Reading })
}

// What the shell runs in its own group is killed without it.
func TestKillAll(t *testing.T) {
	term, wrote := run(t, `echo ready; sleep 99; echo "ended $?"`)
	wrote("ready")
	time.Sleep(200 * time.Millisecond)
	term.Kill(0, terminal.Terminate)
	wrote("ended 143")
}

// The modes saved come back, and input that wasn't read is taken.
func TestReset(t *testing.T) {
	term, wrote := run(t, `read; stty raw -echo; echo raw; sleep 0.3; stty -a; sleep 99`)
	seen(t, term, "reading", reads)
	term.Save(false)
	term.Type(term.Input("go\n"))
	wrote("raw")
	seen(t, term, "raw", func(at terminal.State) bool { return !at.Lines && !at.Signals })
	term.Reset()
	if at, _ := term.Look(); !at.Lines || !at.Echo || !at.Signals {
		t.Errorf("reset: %+v", at)
	}
	wrote(" icanon")
	term.Type(term.Input("left\n"))
	if unread := term.Unread(); unread != "left\n" {
		t.Errorf("unread: %q", unread)
	}
}
