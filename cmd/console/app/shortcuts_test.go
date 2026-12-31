package app

import "testing"

func TestShortcutPlace(t *testing.T) {
	all := []shortcut{
		{Name: "src", Folder: "~/src"},
		{Name: "logs", Host: "devbox", Folder: "/var/log", Shell: "zsh", Run: "tail -F app.log"},
		{Name: "old", Host: "Ubuntu", Folder: "~"},
		{Name: "debian", Host: "Debian", Folder: "~/x"},
	}
	here := Config{WSL: true, Distro: "Debian"}
	for name, want := range map[string]place{
		"src":    {Host: ".", To: "Debian", Dir: "~/src"},
		"logs":   {Host: "devbox", To: "devbox", Dir: "/var/log", Shell: "zsh", Run: "tail -F app.log"},
		"old":    {Host: "wsl:Ubuntu", To: "Ubuntu", Dir: "~"},
		"debian": {Host: ".", To: "Debian", Dir: "~/x"},
		"gone":   {},
	} {
		c := here
		c.Shortcut = name
		if got := shortcutPlace(all, c, []string{"Debian", "Ubuntu"}); got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}
