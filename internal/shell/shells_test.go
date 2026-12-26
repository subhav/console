package shell

import (
	"strings"
	"testing"
	"time"
)

// What shells do alike, where a transcript (transcript_test.go) would not do.

// rcfile is a startup file of each shell there is, for a session's.
var rcfile = map[string]string{
	"bash": ".profile",
}

// each runs a test with each of the shells, or with none given, all there are.
func each(t *testing.T, test func(t *testing.T, shell string), shells ...string) {
	if len(shells) == 0 {
		for shell := range rcfile {
			shells = append(shells, shell)
		}
	}
	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			test(t, shell)
		})
	}
}

// An interrupted command does no more, and the shell goes on.
func TestInterrupt(t *testing.T) {
	commands := []string{
		"sleep 5; echo after",
		"while :; do :; done; echo after", // the shell itself gets SIGINT
		"read x; echo after",
		"for i in 1 2; do sleep 5; done; echo after",
		"f() { sleep 5; echo after; }; f; echo after",
		"x=$(sleep 5; echo no); echo after",
	}
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		for _, cmd := range commands {
			id := h.begin(cmd)
			time.Sleep(200 * time.Millisecond)
			h.s.Interrupt(id)
			if e := h.exit(id); e.Code != 130 || strings.Contains(e.stdout, "after") {
				t.Errorf("%q: %+v", cmd, e)
			}
			h.check(step{cmd: "echo $?", stdout: "130\r\n"})
		}
	})
}

// A command reaches the shell whole, however long, and whatever is in it.
func TestCommandArrivesWhole(t *testing.T) {
	const weird = "it's \\ \"q\" $HOME `x` \x01\t é 世界 \\x41"
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		h.check(
			step{cmd: "echo " + strings.Repeat("x", 300_000) + " | wc -c | tr -d ' '", stdout: "300001\r\n"},
			step{cmd: "  \n\t\n"},
		)
		h.check(step{cmd: "cat <<'EOF'\n" + weird + "\nEOF", stdout: weird + "\r\n"})
	})
}
