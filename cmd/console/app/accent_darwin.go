//go:build purego && !nowails

package app

import (
	"fmt"

	"github.com/ebitengine/purego/objc"
)

// accentColor is the accent color the user chose, as CSS has it. A page isn't
// told: WebKit's AccentColor is always blue, so that sites can't tell users
// apart by it. (So is Wails' GetAccentColor, till its app runs.)
func accentColor() string {
	accent := class("NSColor").Send(sel("controlAccentColor"))
	rgb := accent.Send(sel("colorUsingColorSpace:"), class("NSColorSpace").Send(sel("sRGBColorSpace")))
	if rgb == 0 {
		return ""
	}
	part := func(name string) int { return int(objc.Send[float64](rgb, sel(name))*255 + 0.5) }
	return fmt.Sprintf("rgb(%d,%d,%d)", part("redComponent"), part("greenComponent"), part("blueComponent"))
}

// watchAccent calls changed with each accent color the user chooses from now on.
func watchAccent(changed func(color string)) {
	last := accentColor()
	center := class("NSNotificationCenter").Send(sel("defaultCenter"))
	center.Send(sel("addObserverForName:object:queue:usingBlock:"), nsString("NSSystemColorsDidChangeNotification"), objc.ID(0), objc.ID(0),
		objc.NewBlock(func(_ objc.Block, _ objc.ID) {
			if color := accentColor(); color != "" && color != last {
				last = color
				go changed(color) // this is the main thread, which that may wait for
			}
		}))
}
