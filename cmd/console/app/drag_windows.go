//go:build !nowails

package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	win "golang.org/x/sys/windows"
)

// platformDrag moves the window with the pointer, whose button is down on
// the page, as by its title bar.
func platformDrag(window application.Window) {
	application.InvokeSync(func() {
		x, y, ok := w32.GetCursorPos()
		if parent := w32.HWND(window.NativeWindow()); ok && parent != 0 && !window.IsFullscreen() {
			w32.ReleaseCapture()
			// Posted, as it returns once the window's let go of.
			w32.PostMessage(parent, w32.WM_NCLBUTTONDOWN, w32.HTCAPTION, uintptr(uint16(x))|uintptr(uint16(y))<<16)
		}
	})
}

var (
	user32          = win.NewLazySystemDLL("user32.dll")
	windowFromPoint = user32.NewProc("WindowFromPoint")
	getAncestor     = user32.NewProc("GetAncestor")
)

// platformOverTabs reports whether the pointer is over the window's tabs, and
// where in the window: Windows knows which window is in front there, and
// where, on screens of any scale.
func platformOverTabs(window application.Window) (at point, over, known bool) {
	application.InvokeSync(func() {
		const root = 2 // GA_ROOT
		x, y, ok := w32.GetCursorPos()
		hwnd := w32.HWND(window.NativeWindow())
		if !ok || hwnd == 0 {
			return
		}
		under, _, _ := windowFromPoint.Call(uintptr(uint32(x)) | uintptr(uint32(y))<<32) // a POINT
		under, _, _ = getAncestor.Call(under, root)                                      // not the page's in it
		x, y, known = w32.ScreenToClient(hwnd, x, y)
		dpi := int(w32.GetDpiForWindow(hwnd))
		at = point{x * 96 / dpi, y * 96 / dpi}
		over = under == uintptr(hwnd) && at.Y < tabsHeight
	})
	return at, over, known
}

// platformTitleClick does what a click of the title bar does: a second, and
// one of the right button, which shows the window's menu at the pointer.
func platformTitleClick(window application.Window, click string) {
	switch click {
	case "double":
		window.ToggleMaximise()
	case "right":
		showWindowMenu(window)
	}
}

func showWindowMenu(window application.Window) {
	// What the taskbar sends for it. Windows' headers don't name it; but it
	// has Windows enable what applies (Restore, or Maximize) and do what's
	// chosen, which there's otherwise a function for each part of.
	const popupSystemMenu = 0x313
	application.InvokeSync(func() {
		x, y, ok := w32.GetCursorPos()
		if parent := w32.HWND(window.NativeWindow()); ok && parent != 0 {
			w32.PostMessage(parent, popupSystemMenu, 0, uintptr(uint16(x))|uintptr(uint16(y))<<16)
		}
	})
}

// dragging sees each message to a window of the app's before Wails does, and
// says whether it's done with.
//
// As a window begins to move, Wails takes the focus from the page, to close
// any list of a <select>, and at once gives it back. Each waits for the
// browser's process, just as the window should follow the pointer, which it
// then did late. The page has no such lists, so that's left out.
func dragging(_ uintptr, msg uint32, _, _ uintptr) (uintptr, bool) {
	return 0, msg == w32.WM_ENTERSIZEMOVE
}
