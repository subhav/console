package app

import (
	"strings"
	"sync"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// logFont is a LOGFONTW: a font, as GDI has it.
type logFont struct {
	height, width, escapement, orientation, weight       int32
	italic, underline, strikeOut, charSet                byte
	outPrecision, clipPrecision, quality, pitchAndFamily byte
	face                                                 [32]uint16
}

// enumerating are the fonts found so far, by the one call there is at a time.
var enumerating struct {
	sync.Mutex
	fonts []string
}

// foundFont is called with each family. GDI has each of a family's weights but
// the regular and the bold as one of its own ("Cascadia Code Light"), which it's
// told by, and a page has them by theirs. One that starts with @ is for text that
// goes down; and browsers draw none that's a bitmap.
var foundFont = sync.OnceValue(func() uintptr {
	return win.NewCallback(func(font *logFont, _, kind, _ uintptr) uintptr {
		const pitch, fixed, regular, bitmap = 3, 1, 400, 1
		name := win.UTF16ToString(font.face[:])
		if font.pitchAndFamily&pitch == fixed && font.weight == regular && kind&bitmap == 0 && !strings.HasPrefix(name, "@") {
			enumerating.fonts = append(enumerating.fonts, name)
		}
		return 1 // go on
	})
})

// monoFonts are GDI's, of those that can write English.
func monoFonts() []string {
	enumerating.Lock()
	defer enumerating.Unlock()
	enumerating.fonts = nil
	user, gdi := win.NewLazySystemDLL("user32.dll"), win.NewLazySystemDLL("gdi32.dll")
	screen, _, _ := user.NewProc("GetDC").Call(0)
	defer user.NewProc("ReleaseDC").Call(0, screen)
	all := logFont{} // its charSet is ANSI_CHARSET
	gdi.NewProc("EnumFontFamiliesExW").Call(screen, uintptr(unsafe.Pointer(&all)), foundFont(), 0, 0)
	return enumerating.fonts
}
