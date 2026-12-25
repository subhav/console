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
	for _, sh := range []string{"bash", "zsh", "fish", "osh"} {
		t.Run(sh, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, "dir")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			os.WriteFile(filepath.Join(home, ".zshrc"), nil, 0o644)
			h := startWith(t, Options{Shell: sh, Dir: dir, Env: append(os.Environ(), "HOME="+home)})

			id := 0
			for _, typed := range []string{"", "$", "a", `"`, "'", "$HOME/dir/", `"$HOME/dir/`, "~/dir/"} {
				id++
				found := 0
				for _, item := range h.complete(id, "cat "+typed).Items {
					i := slices.IndexFunc(names, func(name string) bool {
						return item.Label == name || strings.HasSuffix(item.Label, "/dir/"+name)
					})
					if i < 0 {
						continue // a variable, say
					}
					found++
					id++
					line := "cat " + item.Insert
					if sh == "fish" && strings.ContainsAny(typed, `'"`) {
						line += typed[:1] // which fish leaves open
					}
					h.run(id, line)
					if got := h.out[id]["stdout"]; got != names[i] {
						t.Errorf("%q, %q: %s wrote %q", typed, item.Label, line, got)
					}
					if os.Remove(filepath.Join(dir, "ran")) == nil {
						t.Errorf("%q, %q: %s ran it", typed, item.Label, line)
					}
				}
				t.Logf("%q: %d files", typed, found)
			}
		})
	}
}
