//go:build purego && !nowails

package app

import (
	"strings"

	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// monoFonts are AppKit's. Those whose names start with a dot are the system's own.
func monoFonts() (fonts []string) {
	application.InvokeSync(func() {
		const fixedPitch = 1 << 10 // NSFixedPitchFontMask
		names := class("NSFontManager").Send(sel("sharedFontManager")).Send(sel("availableFontNamesWithTraits:"), fixedPitch)
		for i := range objc.Send[uint](names, sel("count")) {
			font := class("NSFont").Send(sel("fontWithName:size:"), names.Send(sel("objectAtIndex:"), i), 13.0)
			family := objc.Send[string](font.Send(sel("familyName")), sel("UTF8String"))
			if family != "" && !strings.HasPrefix(family, ".") {
				fonts = append(fonts, family)
			}
		}
	})
	return fonts
}
