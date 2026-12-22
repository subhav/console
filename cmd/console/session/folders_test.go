package session

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, d := range []string{"src/web", "src/Weird", "src/.hidden", "srv"} {
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	os.WriteFile(home+"/src/wet", nil, 0o644)
	os.Symlink(home+"/srv", home+"/src/wear")
	for _, tc := range []struct {
		typed string
		want  []string
	}{
		{"", []string{"src", "srv"}},
		{"sr", []string{"src", "srv"}},
		{"src/", []string{"src/Weird", "src/wear", "src/web"}},
		{"src/we", []string{"src/Weird", "src/wear", "src/web"}},
		{"src/.", []string{"src/.hidden"}},
		{"~/src/web", []string{"~/src/web"}},
		{home + "/src/w", []string{home + "/src/Weird", home + "/src/wear", home + "/src/web"}},
		{"../none/", nil},
		{"~", []string{"~"}},
	} {
		if got := folders(home, tc.typed); !slices.Equal(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.typed, got, tc.want)
		}
	}
	for typed, want := range map[string]string{"~": home, "~/src": home + "/src", "../x": filepath.Dir(home) + "/x", "/a/../b": "/b", "": home} {
		if got := fullPath(home, typed); got != want {
			t.Errorf("%q is %q, want %q", typed, got, want)
		}
	}
}
