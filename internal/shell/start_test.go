//go:build unix

package shell

import (
	"slices"
	"testing"
)

// dialog keeps to the alternate screen, unless the user has options of theirs.
func TestDialogOptions(t *testing.T) {
	for _, c := range []struct{ env, want string }{
		{"A=b", "DIALOGOPTS=--keep-tite"},
		{"DIALOGOPTS=--no-mouse", "DIALOGOPTS=--no-mouse"},
	} {
		s := &Shell{tmp: t.TempDir()}
		env, err := s.environment(Options{Env: []string{c.env}})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(env, c.want) || c.env != "A=b" && slices.Contains(env, "DIALOGOPTS=--keep-tite") {
			t.Errorf("with %s: %q", c.env, env)
		}
	}
}
