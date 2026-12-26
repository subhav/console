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

// The variables a session is asked to watch are reported as they change.
func TestVars(t *testing.T) {
	const set, unset = `export VIRTUAL_ENV=/p/.venv; name="a b"`, `unset VIRTUAL_ENV`
	each(t, func(t *testing.T, shell string) {
		h := startWith(t, Options{Shell: shell, Vars: []string{"VIRTUAL_ENV", "name"}})
		any := func(Vars) bool { return true }
		if e := until(h, any); e.Vars["VIRTUAL_ENV"] != "" || e.Vars["name"] != "" {
			t.Errorf("at the start: %v", e.Vars)
		}
		for _, c := range []struct{ cmd, venv, name string }{
			{set, "/p/.venv", "a b"},
			{unset, "", "a b"},
		} {
			// Its vars may come before its Exit, or after.
			h.log = nil
			h.run(c.cmd)
			if len(logged[Vars](h)) == 0 {
				until(h, any)
			}
			if e := logged[Vars](h)[0]; e.Vars["VIRTUAL_ENV"] != c.venv || e.Vars["name"] != c.name {
				t.Errorf("after %s: %v", c.cmd, e.Vars)
			}
			// Unchanged by the next, it isn't reported again.
			h.log = nil
			h.run("true")
			h.run("true") // by now, the last one's vars were read
			for _, e := range logged[Vars](h) {
				t.Errorf("reported unchanged: %v", e.Vars)
			}
		}
		h.check(step{cmd: `env | sed -n /^RAGGEDY_VARS=/p`}) // commands don't see it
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
