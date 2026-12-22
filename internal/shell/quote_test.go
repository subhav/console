package shell

import (
	"os"
	"os/exec"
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
			if _, err := exec.LookPath(sh); err != nil {
				t.Skip(sh + " isn't installed")
			}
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
			s, err := Start(Options{Shell: sh, Dir: dir, Env: append(os.Environ(), "HOME="+home)})
			if err != nil {
				t.Fatal(err)
			}
			h := &harness{t: t, s: s, out: map[int]map[string]string{}}
			defer s.Close()
			h.until(func(e Event) bool { return e.Kind == Ready })

			id := 0
			for _, typed := range []string{"", "$", "a", `"`, "'", "$HOME/dir/", `"$HOME/dir/`, "~/dir/"} {
				id++
				if err := s.Complete(id, 0, "cat "+typed); err != nil {
					t.Fatal(err)
				}
				req := id
				items := h.until(func(e Event) bool { return e.Kind == Completions && e.Req == req }).Items
				found := 0
				for _, item := range items {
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
