//go:build !nowails

package app

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	win "golang.org/x/sys/windows"
)

// floating is a dragged tab where no page of ours draws it: a picture that
// follows the pointer, in a small window with nothing else. The page it's
// from makes the picture (web/src/app/tab-picture.js).
var floating struct {
	sync.Mutex
	window    w32.HWND
	x, y      int  // where in it the pointer has it
	on        bool // it's to be seen
	following bool // follow is running
}

// platformPicture has the picture for when it's shown: a PNG, and where in it
// the pointer has it.
func platformPicture(p tabPicture) (err error) {
	src, err := png.Decode(bytes.NewReader(p.PNG))
	if err != nil {
		return err
	}
	img := image.NewRGBA(image.Rectangle{Max: src.Bounds().Size()})
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	floating.Lock()
	defer floating.Unlock()
	floating.x, floating.y = p.X, p.Y
	application.InvokeSync(func() { // a window is its thread's, which has to see to its messages
		if floating.window == 0 {
			// Under the pointer, but never what it's over, for Windows or for platformOverTabs.
			const style = w32.WS_POPUP | w32.WS_DISABLED
			const ex = w32.WS_EX_LAYERED | w32.WS_EX_TRANSPARENT | w32.WS_EX_TOPMOST | w32.WS_EX_TOOLWINDOW | w32.WS_EX_NOACTIVATE
			class, _ := win.UTF16PtrFromString("Static")
			floating.window = w32.CreateWindowEx(ex, class, nil, style, 0, 0, 0, 0, 0, 0, 0, nil)
		}
		if floating.window == 0 || !setPicture(floating.window, img) {
			err = errors.New("no window for a tab's picture")
		}
	})
	return err
}

// setPicture has a layered window be a picture, see-through where that is.
func setPicture(window w32.HWND, img *image.RGBA) bool {
	size := img.Bounds().Size()
	info := w32.BITMAPINFO{BmiHeader: w32.BITMAPINFOHEADER{
		BiWidth: int32(size.X), BiHeight: int32(-size.Y), // from the top down
		BiPlanes: 1, BiBitCount: 32, BiCompression: w32.BI_RGB,
	}}
	info.BmiHeader.BiSize = uint32(unsafe.Sizeof(info.BmiHeader))
	dc := w32.CreateCompatibleDC(0)
	defer w32.DeleteDC(dc)
	var bits unsafe.Pointer
	bitmap := w32.CreateDIBSection(dc, &info, w32.DIB_RGB_COLORS, &bits, 0, 0)
	if bitmap == 0 || bits == nil {
		return false
	}
	defer w32.DeleteObject(w32.HGDIOBJ(bitmap))
	to := unsafe.Slice((*byte)(bits), len(img.Pix))
	for i := 0; i < len(to); i += 4 {
		p := img.Pix[i : i+4]
		to[i], to[i+1], to[i+2], to[i+3] = p[2], p[1], p[0], p[3]
	}
	old := w32.SelectObject(dc, w32.HGDIOBJ(bitmap))
	defer w32.SelectObject(dc, old)
	const perPixel = 1 // AC_SRC_ALPHA
	blend := w32.BLENDFUNCTION{SourceConstantAlpha: 255, AlphaFormat: perPixel}
	const ulwAlpha = 2
	return w32.UpdateLayeredWindow(window, 0, nil, &w32.SIZE{CX: int32(size.X), CY: int32(size.Y)}, dc, &w32.POINT{}, 0, &blend, ulwAlpha)
}

// platformFloat shows the picture at the pointer, or no longer.
func platformFloat(_ application.Window, on bool) {
	floating.Lock()
	defer floating.Unlock()
	floating.on = on && floating.window != 0
	if floating.on && !floating.following {
		floating.following = true
		go follow()
	}
}

var dwmFlush = win.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")

// follow has the picture go with the pointer, once for each time the screen's
// drawn. It stays a little longer than it's to be seen, for the page that
// draws the tab from then on to have done so.
func follow() {
	const longer = 3
	for left := longer; left > 0; {
		floating.Lock()
		// If its page has gone, nothing says that it's let go: no button's pressed.
		if floating.on && w32.GetAsyncKeyState(w32.VK_LBUTTON)&0x8000 == 0 && w32.GetAsyncKeyState(w32.VK_RBUTTON)&0x8000 == 0 {
			floating.on = false
		}
		left--
		if floating.on {
			left = longer
		}
		if left == 0 {
			w32.ShowWindow(floating.window, w32.SW_HIDE)
			floating.following = false
		} else if x, y, ok := w32.GetCursorPos(); ok {
			w32.SetWindowPos(floating.window, w32.HWND_TOPMOST, x-floating.x, y-floating.y, 0, 0, w32.SWP_NOSIZE|w32.SWP_NOACTIVATE|w32.SWP_SHOWWINDOW)
		}
		floating.Unlock()
		if failed, _, _ := dwmFlush.Call(); failed != 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
}
