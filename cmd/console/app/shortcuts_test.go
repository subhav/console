package app

import "testing"

func TestShortcutPlace(t *testing.T) {
	all := []shortcut{
		{Name: "src", Folder: "~/src"},
		{Name: "logs", Host: "devbox", Folder: "/var/log", Shell: "zsh", Run: "tail -F app.log"},
		{Name: "old", Host: "Ubuntu", Folder: "~"},
		{Name: "debian", Host: "Debian", Folder: "~/x"},
	}
	for name, want := range map[string]place{
		"src":    {Host: ".", Dir: "~/src"},
		"logs":   {Host: "devbox", To: "devbox", Dir: "/var/log", Shell: "zsh", Run: "tail -F app.log"},
		"old":    {Host: "wsl:Ubuntu", To: "Ubuntu", Dir: "~"},
		"debian": {Host: "wsl:Debian", To: "Debian", Dir: "~/x"},
		"gone":   {},
	} {
		if got := shortcutPlace(all, Config{Shortcut: name}, []string{"Debian", "Ubuntu"}); got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}
