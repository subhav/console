package app

import "testing"

func TestHasLibadwaita(t *testing.T) {
	for version, want := range map[string]bool{"42.9": false, "43.0": true, "50.rc": true, "3.38.4": false, "": false} {
		if got := hasLibadwaita(version); got != want {
			t.Errorf("GNOME %q: %v, want %v", version, got, want)
		}
	}
}
