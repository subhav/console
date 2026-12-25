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
	accent := objc.ID(objc.GetClass("NSColor")).Send(objc.RegisterName("controlAccentColor"))
	rgb := accent.Send(objc.RegisterName("colorUsingColorSpace:"), objc.ID(objc.GetClass("NSColorSpace")).Send(objc.RegisterName("sRGBColorSpace")))
	if rgb == 0 {
		return ""
	}
	part := func(name string) int { return int(objc.Send[float64](rgb, objc.RegisterName(name))*255 + 0.5) }
	return fmt.Sprintf("rgb(%d,%d,%d)", part("redComponent"), part("greenComponent"), part("blueComponent"))
}

// watchAccent calls changed with each accent color the user chooses from now on.
func watchAccent(changed func(color string)) {
	name := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "NSSystemColorsDidChangeNotification")
	center := objc.ID(objc.GetClass("NSNotificationCenter")).Send(objc.RegisterName("defaultCenter"))
	last := accentColor()
	center.Send(objc.RegisterName("addObserverForName:object:queue:usingBlock:"), name, objc.ID(0), objc.ID(0),
		objc.NewBlock(func(_ objc.Block, _ objc.ID) {
			if color := accentColor(); color != "" && color != last {
				last = color
				go changed(color) // this is the main thread, which that may wait for
			}
		}))
}
