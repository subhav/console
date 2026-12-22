//go:build !nowails

package app

import (
	"encoding/json"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// The page draws the title bar, but WebView2's window has the mouse there, so
// Windows doesn't know of it: pointing at the maximize button wouldn't show
// the snap layouts. So two windows of ours, which show nothing, are over the
// page's: one where the title bar is empty, one on the maximize button. They
// tell Windows that's what they are. Windows Terminal does the same
// (NonClientIslandWindow.cpp), as only its composition hosting has WebView2
// tell Windows itself.

// titleBar is where the page has its parts, each as left, top, width and
// height, in the screen's pixels; or none, as a menu is open.
type titleBar struct{ Caption, Maximize [4]int }

// titlePart is a window over a part of the title bar.
type titlePart struct {
	parent w32.HWND
	hit    uintptr // what it is, to Windows: HTCAPTION, HTMAXBUTTON
	// changed is told how the button looks: "hover", "pressed" or "".
	changed func(look string)
	clicked func()
	look    string
}

// titleParts are those there are. Only the thread of the windows uses it.
var titleParts = map[w32.HWND]*titlePart{}

// platformTitleBar puts them where the page says.
func platformTitleBar(window application.Window, at string) {
	var bar titleBar
	if json.Unmarshal([]byte(at), &bar) != nil {
		return
	}
	application.InvokeSync(func() {
		parent := w32.HWND(window.NativeWindow())
		if parent == 0 {
			return
		}
		placeTitlePart(parent, w32.HTCAPTION, bar.Caption, nil, nil)
		placeTitlePart(parent, w32.HTMAXBUTTON, bar.Maximize, func(look string) {
			// Not from here, which the page's script would wait for.
			go tell(window, "frame", map[string]any{"maximizeButton": look})
		}, func() { go window.ToggleMaximise() })
	})
}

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

const titlePartClass = "ConsoleTitlePart"

var setLayeredWindowAttributes = syscall.NewLazyDLL("user32.dll").NewProc("SetLayeredWindowAttributes")

var registerTitlePart = sync.OnceFunc(func() {
	class := w32.WNDCLASSEX{
		Style:     w32.CS_DBLCLKS,
		WndProc:   syscall.NewCallback(titlePartProc),
		Instance:  w32.GetModuleHandle(""),
		Cursor:    w32.LoadCursorWithResourceID(0, w32.IDC_ARROW),
		ClassName: w32.MustStringToUTF16Ptr(titlePartClass),
	}
	class.Size = uint32(unsafe.Sizeof(class))
	w32.RegisterClassEx(&class)
})

// placeTitlePart puts a window's part of a kind somewhere in it, over the
// page: made, if there's none yet; hidden, if that has no size.
func placeTitlePart(parent w32.HWND, hit uintptr, at [4]int, changed func(string), clicked func()) {
	var hwnd w32.HWND
	for h, p := range titleParts {
		if p.parent == parent && p.hit == hit {
			hwnd = h
		}
	}
	if hwnd == 0 {
		registerTitlePart()
		// Layered, or it would hide the page under it, and show the window's
		// backdrop there.
		hwnd = w32.CreateWindowEx(w32.WS_EX_LAYERED|w32.WS_EX_NOREDIRECTIONBITMAP, w32.MustStringToUTF16Ptr(titlePartClass), nil, w32.WS_CHILD|w32.WS_CLIPSIBLINGS,
			0, 0, 0, 0, parent, 0, w32.GetModuleHandle(""), nil)
		if hwnd == 0 {
			return
		}
		setLayeredWindowAttributes.Call(hwnd, 0, 255, w32.LWA_ALPHA) // till when, it isn't shown, or pointed at
		titleParts[hwnd] = &titlePart{parent: parent, hit: hit, changed: changed, clicked: clicked}
	}
	flags := uint(w32.SWP_NOACTIVATE | w32.SWP_SHOWWINDOW)
	if at[2] <= 0 || at[3] <= 0 {
		flags = w32.SWP_NOACTIVATE | w32.SWP_HIDEWINDOW
		titleParts[hwnd].show("")
	}
	w32.SetWindowPos(hwnd, w32.HWND_TOP, at[0], at[1], at[2], at[3], flags)
}

// show has the page draw the button so.
func (p *titlePart) show(look string) {
	if look != p.look && p.changed != nil {
		p.changed(look)
	}
	p.look = look
}

func titlePartProc(hwnd w32.HWND, msg uint32, wparam, lparam uintptr) uintptr {
	p := titleParts[hwnd]
	if p == nil {
		return w32.DefWindowProc(hwnd, msg, wparam, lparam)
	}
	switch msg {
	case w32.WM_NCDESTROY:
		delete(titleParts, hwnd)
	case w32.WM_NCHITTEST:
		return p.hit
	case w32.WM_ERASEBKGND:
		return 1 // it shows what's under it
	}
	if p.hit == w32.HTMAXBUTTON {
		switch msg {
		case w32.WM_NCMOUSEMOVE:
			if p.look == "" {
				p.show("hover")
				track := w32.TRACKMOUSEEVENT{DwFlags: w32.TME_LEAVE | w32.TME_NONCLIENT, HwndTrack: hwnd}
				track.CbSize = uint32(unsafe.Sizeof(track))
				w32.TrackMouseEvent(&track)
			}
		case w32.WM_NCMOUSELEAVE:
			p.show("")
		case w32.WM_NCLBUTTONDOWN, w32.WM_NCLBUTTONDBLCLK:
			p.show("pressed")
			return 0 // Windows would draw its own button
		case w32.WM_NCLBUTTONUP:
			if p.look == "pressed" {
				p.show("hover")
				p.clicked()
			}
			return 0
		}
		return w32.DefWindowProc(hwnd, msg, wparam, lparam)
	}
	switch msg {
	case w32.WM_NCLBUTTONDOWN, w32.WM_NCLBUTTONUP, w32.WM_NCLBUTTONDBLCLK:
		// The window is what moves, or is maximized.
		return w32.SendMessage(p.parent, msg, wparam, lparam)
	case w32.WM_NCRBUTTONUP:
		// The window's menu, as title bars have.
		menu := w32.GetSystemMenu(p.parent, false)
		if command := w32.TrackPopupMenuCommand(menu, w32.TPM_RIGHTBUTTON, w32.GET_X_LPARAM(lparam), w32.GET_Y_LPARAM(lparam), p.parent, nil); command != 0 {
			w32.PostMessage(p.parent, w32.WM_SYSCOMMAND, command, 0)
		}
		return 0
	}
	return w32.DefWindowProc(hwnd, msg, wparam, lparam)
}
