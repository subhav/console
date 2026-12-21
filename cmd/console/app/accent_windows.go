package app

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// accentColor is the accent color the user chose in Windows, as CSS has it;
// or "", for the console's own.
func accentColor() string {
	color, err := w32.GetAccentColor()
	if err != nil {
		log.Printf("no accent color from Windows: %v", err)
		return ""
	}
	return color
}
