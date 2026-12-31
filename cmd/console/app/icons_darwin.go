//go:build purego && !nowails

package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io/fs"
	"path"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// desktopIcons is the client's files, but for the icons of the window's own
// buttons, which are the system's: SF Symbols, which an app may show but not
// ship. What this macOS has none of is still the client's.
func desktopIcons(client fs.FS) fs.FS {
	return symbols{client, sync.OnceValue(drawSymbols)}
}

// symbolNames are the system's, by the client's icons in static/icons.
var symbolNames = map[string]string{
	"sessions.svg":     "square.on.square",
	"ports.svg":        "arrow.left.arrow.right",
	"search.svg":       "magnifyingglass",
	"more.svg":         "ellipsis",
	"new-tab.svg":      "plus",
	"close.svg":        "xmark",
	"chevron.svg":      "chevron.down",
	"console.svg":      "terminal",
	"agent.svg":        "bubble.left",
	"host.svg":         "display",
	"disconnected.svg": "display.trianglebadge.exclamationmark",
	"star.svg":         "star",
	"starred.svg":      "star.fill",
	"dock-left.svg":    "sidebar.left",
	"dock-right.svg":   "sidebar.right",
	"dock-bottom.svg":  "rectangle.bottomthird.inset.filled",
}

type symbols struct {
	fs.FS
	drawn func() map[string][]byte
}

func (s symbols) Open(name string) (fs.File, error) {
	if dir, file := path.Split(name); dir == "static/icons/" {
		if svg, ok := s.drawn()[file]; ok {
			return symbolFile{bytes.NewReader(svg), file}, nil
		}
	}
	return s.FS.Open(name)
}

// symbolFile is a file with a symbol in it, and what fs.Stat says of it.
type symbolFile struct {
	*bytes.Reader
	name string
}

func (f symbolFile) Stat() (fs.FileInfo, error) { return f, nil }
func (f symbolFile) Close() error               { return nil }
func (f symbolFile) Name() string               { return f.name }
func (f symbolFile) Mode() fs.FileMode          { return 0o444 }
func (f symbolFile) ModTime() time.Time         { return time.Time{} }
func (f symbolFile) IsDir() bool                { return false }
func (f symbolFile) Sys() any                   { return nil }

// symbolSize is the points a symbol is drawn at: four times and more what it
// shows at, so that it's sharp on any screen.
const symbolSize = 64

// drawSymbols draws the symbols there are, by the client's names for them.
func drawSymbols() map[string][]byte {
	runtime.LockOSThread() // the pool is the thread's
	defer runtime.UnlockOSThread()
	pool := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
	defer pool.Send(sel("drain"))

	const regularWeight, mediumScale = 0, 2
	look := class("NSImageSymbolConfiguration").Send(sel("configurationWithPointSize:weight:scale:"), float64(symbolSize), float64(regularWeight), mediumScale)
	drawn := map[string][]byte{}
	for file, name := range symbolNames {
		image := class("NSImage").Send(sel("imageWithSystemSymbolName:accessibilityDescription:"), nsString(name), objc.ID(0))
		image = image.Send(sel("imageWithSymbolConfiguration:"), look)
		pixels := class("NSBitmapImageRep").Send(sel("imageRepWithData:"), image.Send(sel("TIFFRepresentation")))
		const png = 4
		data := pixels.Send(sel("representationUsingType:properties:"), png, class("NSDictionary").Send(sel("dictionary")))
		n := objc.Send[int](data, sel("length"))
		if n == 0 {
			continue // none by that name, and nil all the way here
		}
		size := objc.Send[struct{ Width, Height float64 }](image, sel("size"))
		drawn[file] = symbolSVG(unsafe.Slice(objc.Send[*byte](data, sel("bytes")), n), size.Width, size.Height)
	}
	return drawn
}

// symbolSVG is a PNG of a symbol in the middle of a square, as the client's
// icons are: each at the size it has beside the others.
func symbolSVG(png []byte, width, height float64) []byte {
	side := max(symbolSize*1.25, width, height)
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g"><image x="%g" y="%g" width="%g" height="%g" href="data:image/png;base64,%s"/></svg>`,
		side, side, (side-width)/2, (side-height)/2, width, height, base64.StdEncoding.EncodeToString(png))
}
