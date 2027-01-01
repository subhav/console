//go:build unix

package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Whatever a file is called, completing its name and running the command
// names the file, and runs nothing.
func TestCompletedNamesAreInert(t *testing.T) {
	names := []string{
		"$(touch ran)", "`touch ran`", "$HOME;touch ran", "${x:-$(touch ran)}",
		"a;touch ran", "a $(touch ran)", "a'; touch ran; '", `a\'; touch ran; '`, `a"; touch ran; "`,
		"(touch ran)", "~;touch ran", `a\`, "{touch,ran}", "*",
	}
	each(t, func(t *testing.T, sh string) {
		fs := files{}
		for _, name := range names {
			fs["dir/"+name] = name
		}
		home := newHome(t, fs)
		dir := filepath.Join(home, "dir")
		h := startWith(t, Options{Shell: sh, Dir: dir, Env: append(os.Environ(), "HOME="+home)})

		for _, typed := range []string{"", "$", "a", `"`, "'", "$HOME/dir/", `"$HOME/dir/`, "~/dir/"} {
			found := 0
			for _, item := range h.complete("cat " + typed).Items {
				i := slices.IndexFunc(names, func(name string) bool {
					return item.Label == name || strings.HasSuffix(item.Label, "/dir/"+name)
				})
				if i < 0 {
					continue // a variable, say
				}
				found++
				line := "cat " + item.Insert
				if sh == "fish" && strings.ContainsAny(typed, `'"`) {
					line += typed[:1] // which fish leaves open
				}
				if got := h.run(line).stdout; got != names[i] {
					t.Errorf("%q, %q: %s wrote %q", typed, item.Label, line, got)
				}
				if os.Remove(filepath.Join(dir, "ran")) == nil {
					t.Errorf("%q, %q: %s ran it", typed, item.Label, line)
				}
			}
			t.Logf("%q: %d files", typed, found)
		}
	}, "bash", "zsh", "fish", "osh")
}
