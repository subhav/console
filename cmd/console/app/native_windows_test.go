//go:build !nowails

package app

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Wails isn't told a drag begins; the rest it is.
func TestDragging(t *testing.T) {
	for msg, want := range map[uint32]bool{
		w32.WM_ENTERSIZEMOVE: true, w32.WM_EXITSIZEMOVE: false, w32.WM_MOVE: false, w32.WM_NCHITTEST: false,
	} {
		if _, done := dragging(0, msg, 0, 0); done != want {
			t.Errorf("message %#x: done %v", msg, done)
		}
	}
}
