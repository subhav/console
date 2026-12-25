//go:build purego && !nowails

package app

import "testing"

func TestHasGlass(t *testing.T) {
	for version, want := range map[string]bool{"12.7.6": false, "15.5": false, "16.0": false, "26.0": true, "27.1": true, "": false} {
		if got := hasGlass(version); got != want {
			t.Errorf("%q: %v", version, got)
		}
	}
}
