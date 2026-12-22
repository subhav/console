//go:build !nowails

package app

import (
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Windows asks a window's parts what they are, and tells them of the mouse.
func TestTitleParts(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var got []uint32
	class := w32.WNDCLASSEX{
		WndProc: syscall.NewCallback(func(hwnd w32.HWND, msg uint32, wparam, lparam uintptr) uintptr {
			if msg == w32.WM_NCLBUTTONDOWN || msg == w32.WM_NCLBUTTONDBLCLK {
				if wparam != w32.HTCAPTION || lparam != 5<<16|7 {
					t.Errorf("message %#x with %d, %#x", msg, wparam, lparam)
				}
				got = append(got, msg)
				return 0
			}
			return w32.DefWindowProc(hwnd, msg, wparam, lparam)
		}),
		Instance: w32.GetModuleHandle(""), ClassName: w32.MustStringToUTF16Ptr("test"),
	}
	class.Size = uint32(unsafe.Sizeof(class))
	w32.RegisterClassEx(&class)
	parent := w32.CreateWindowEx(0, class.ClassName, nil, w32.WS_OVERLAPPEDWINDOW, 0, 0, 400, 300, 0, 0, class.Instance, nil)
	if parent == 0 {
		t.Skip("no windows here")
	}
	var looks []string
	clicks := 0
	place := func(caption, maximize [4]int) (c, m w32.HWND) {
		placeTitlePart(parent, w32.HTCAPTION, caption, nil, nil)
		placeTitlePart(parent, w32.HTMAXBUTTON, maximize, func(l string) { looks = append(looks, l) }, func() { clicks++ })
		for h, p := range titleParts {
			if p.hit == w32.HTCAPTION {
				c = h
			} else {
				m = h
			}
		}
		return c, m
	}
	place([4]int{0, 4, 100, 36}, [4]int{100, 4, 46, 36})
	caption, maximize := place([4]int{10, 4, 90, 36}, [4]int{100, 4, 46, 36})
	if len(titleParts) != 2 {
		t.Fatalf("%d parts", len(titleParts))
	}
	if r := w32.GetWindowRect(caption); r.Right-r.Left != 90 || r.Bottom-r.Top != 36 {
		t.Errorf("the caption is at %v", r)
	}
	if h := w32.SendMessage(caption, w32.WM_NCHITTEST, 0, 0); h != w32.HTCAPTION {
		t.Errorf("the caption is %d", h)
	}
	if h := w32.SendMessage(maximize, w32.WM_NCHITTEST, 0, 0); h != w32.HTMAXBUTTON {
		t.Errorf("the button is %d", h)
	}
	w32.SendMessage(caption, w32.WM_NCLBUTTONDOWN, w32.HTCAPTION, 5<<16|7)
	w32.SendMessage(caption, w32.WM_NCLBUTTONDBLCLK, w32.HTCAPTION, 5<<16|7)
	if want := []uint32{w32.WM_NCLBUTTONDOWN, w32.WM_NCLBUTTONDBLCLK}; !slices.Equal(got, want) {
		t.Errorf("the window got %#x, want %#x", got, want)
	}
	for _, msg := range []uint32{w32.WM_NCMOUSEMOVE, w32.WM_NCLBUTTONDOWN, w32.WM_NCMOUSEMOVE, w32.WM_NCLBUTTONUP, w32.WM_NCMOUSELEAVE, w32.WM_NCLBUTTONUP} {
		w32.SendMessage(maximize, msg, w32.HTMAXBUTTON, 0)
	}
	if want := []string{"hover", "pressed", "hover", ""}; !slices.Equal(looks, want) || clicks != 1 {
		t.Errorf("the button looked %q, and was clicked %d times", looks, clicks)
	}
	const seeThrough = w32.WS_EX_LAYERED | w32.WS_EX_NOREDIRECTIONBITMAP
	if style := w32.GetWindowLong(maximize, w32.GWL_EXSTYLE); style&seeThrough != seeThrough {
		t.Errorf("the page isn't seen through it: style %#x", style)
	}
	place([4]int{}, [4]int{})
	if w32.IsWindowVisible(caption) || w32.IsWindowVisible(maximize) {
		t.Error("they're there, with no size")
	}
	w32.DestroyWindow(parent)
	if len(titleParts) != 0 {
		t.Errorf("%d parts are left", len(titleParts))
	}
}

// Wails isn't told a drag begins; the rest it is.
func TestDragging(t *testing.T) {
	for msg, want := range map[uint32]bool{
		w32.WM_ENTERSIZEMOVE: true, w32.WM_EXITSIZEMOVE: false, w32.WM_MOVE: false, w32.WM_NCHITTEST: false,
	} {
		if _, done := dragging(0, msg, 0, 0); done != want {
			t.Errorf("message %#x: done %v", msg, done)
		}
	}
	d := drag{pressed: time.Now(), at: w32.RECT{Left: 100, Top: 100}}
	d.x, d.y, _ = w32.GetCursorPos()
	d.move(&w32.RECT{Left: 90, Top: 100})
	d.move(&w32.RECT{Left: 100, Top: 100})
	if d.moves != 2 || d.most != 10 || d.first != 0 {
		t.Errorf("%+v", d)
	}
}
