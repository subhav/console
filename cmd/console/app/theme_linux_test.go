//go:build purego && !nowails

package app

import (
	"os"
	"path/filepath"
	"testing"
)

// A theme's kept while all it's drawn from is the same.
func TestThemeCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "GTK_THEME"} {
		t.Setenv(name, "")
	}
	write := func(path, text string) {
		path = filepath.Join(home, path)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".themes/Mine/gtk-3.0/gtk.css", "a")
	is := func() string { return themeStamp("Mine", "Sans 11") }

	was := is()
	if css := cachedTheme(was); css != nil {
		t.Errorf("cached before it's drawn: %q", css)
	}
	cacheTheme(was, []byte("drawn"))
	if css := cachedTheme(is()); string(css) != was+"drawn" {
		t.Errorf("cached: %q", css)
	}
	if themeStamp("Other", "Sans 11") == was || themeStamp("Mine", "Sans 12") == was {
		t.Error("the same with another name or font")
	}
	for what, change := range map[string]func(){
		"its files":           func() { write(".themes/Mine/gtk-3.0/gtk.css", "ab") },
		"the user's settings": func() { write(".config/gtk-3.0/gtk.css", "b") },
		"GTK_THEME":           func() { t.Setenv("GTK_THEME", "Mine:dark") },
	} {
		before := is()
		change()
		if is() == before {
			t.Errorf("the same with another of %s", what)
		}
	}
	if cachedTheme(is()) != nil {
		t.Error("still cached")
	}
	if left, _ := os.ReadDir(filepath.Join(home, ".cache/raggedy-console")); len(left) != 1 {
		t.Errorf("left in the cache: %v", left)
	}
}
