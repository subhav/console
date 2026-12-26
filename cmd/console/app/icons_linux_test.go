package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestDesktopIcons(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Thin/index.theme", "[Icon Theme]\nName=Thin\nInherits=Base,Thin\n\n[48x48/actions]\nSize=48\n\n[16x16/actions]\nSize=16\n")
	write("Thin/48x48/actions/view-paged-symbolic.svg", "big")
	write("Thin/16x16/actions/view-paged-symbolic.svg", "thin")
	write("Base/index.theme", "[Icon Theme]\nName=Base\n\n[symbolic]\nSize=16\n")
	write("Base/symbolic/view-paged-symbolic.svg", "base")
	write("Base/symbolic/system-search-symbolic.svg", "base")

	client := fstest.MapFS{}
	for _, name := range []string{"platform/gnome/sessions.svg", "platform/gnome/search.svg", "platform/gnome/more.svg", "icons/sessions.svg"} {
		client["static/"+name] = &fstest.MapFile{Data: []byte("ours")}
	}
	files := themed{client, func() map[string]string { return findIcons([]string{filepath.Join(dir, "none"), dir}, "Thin") }}
	for name, want := range map[string]string{
		"static/platform/gnome/sessions.svg": "thin",
		"static/platform/gnome/search.svg":   "base",
		"static/platform/gnome/more.svg":     "ours",
		"static/icons/sessions.svg":          "ours",
	} {
		if got, err := fs.ReadFile(files, name); err != nil || string(got) != want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, want)
		}
	}
	if icons := findIcons([]string{dir}, ""); len(icons) != 0 {
		t.Errorf("with no theme: %v", icons)
	}
}

func TestFontFamily(t *testing.T) {
	for font, want := range map[string]string{
		"Ubuntu Mono 13": "Ubuntu Mono", "Monospace 10.5": "Monospace", "Iosevka": "Iosevka", "Fira Code": "Fira Code", "": "",
	} {
		if got := fontFamily(font); got != want {
			t.Errorf("%q: %q, want %q", font, got, want)
		}
	}
}
