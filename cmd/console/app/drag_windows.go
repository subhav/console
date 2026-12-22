//go:build !nowails

package app

import (
	"log"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// dragging sees each message to a window of the app's before Wails does, and
// says whether it's done with.
//
// As a window begins to move, Wails takes the focus from the page, to close
// any list of a <select>, and at once gives it back. Each waits for the
// browser's process, just as the window should follow the pointer. The page
// has no such lists, so that's left out.
//
// TODO: The rest logs how far a window is behind the pointer, to find why
// drags begin late on some machines. It can go once that's known.
func dragging(hwnd uintptr, msg uint32, wparam, lparam uintptr) (uintptr, bool) {
	switch msg {
	case w32.WM_NCLBUTTONDOWN:
		if wparam == w32.HTCAPTION {
			lastDrag.press(hwnd)
		}
	case w32.WM_ENTERSIZEMOVE:
		lastDrag.began = time.Now()
		return 0, true
	case w32.WM_MOVING:
		// Where it's about to be.
		lastDrag.move(*(**w32.RECT)(unsafe.Pointer(&lparam)))
	case w32.WM_EXITSIZEMOVE:
		lastDrag.log()
	}
	return 0, false
}

// drag is one of a window, by its title bar.
type drag struct {
	pressed, began, moved time.Time
	x, y                  int // the pointer, as it was pressed
	at                    w32.RECT
	maximized             bool
	first                 int // how far the pointer had gone as the window first moved
	most                  int // the furthest the window was behind it, in pixels
	moves                 int
}

// lastDrag is only the windows' thread's.
var lastDrag drag

func (d *drag) press(hwnd uintptr) {
	*d = drag{pressed: time.Now(), at: *w32.GetWindowRect(hwnd), maximized: w32.IsZoomed(hwnd)}
	d.x, d.y, _ = w32.GetCursorPos()
}

func (d *drag) move(to *w32.RECT) {
	x, y, ok := w32.GetCursorPos()
	if d.pressed.IsZero() || !ok {
		return
	}
	dx, dy := x-d.x, y-d.y
	if d.moves == 0 {
		d.moved, d.first = time.Now(), max(abs(dx), abs(dy))
	}
	d.moves++
	if !d.maximized { // as it's restored, it's not where it was
		d.most = max(d.most, abs(dx-int(to.Left-d.at.Left)), abs(dy-int(to.Top-d.at.Top)))
	}
}

func (d *drag) log() {
	if d.moves > 0 {
		log.Printf("a drag (maximized: %v): began %v after the press, moved %v after, once the pointer had gone %d px; %d moves, at most %d px behind",
			d.maximized, d.began.Sub(d.pressed).Round(time.Millisecond), d.moved.Sub(d.pressed).Round(time.Millisecond), d.first, d.moves, d.most)
	}
	*d = drag{}
}

func abs(n int) int { return max(n, -n) }
