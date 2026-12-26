package shell

import (
	"strings"
	"testing"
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
