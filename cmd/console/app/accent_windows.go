package app

import (
	"fmt"
	"log"
	"runtime"

	win "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// accentKey is where Windows keeps the accent color, in the registry, with its
// lighter and darker shades. Its AccentColorMenu, and AccentColor in DWM's own
// key, can be another color than the one Settings shows, and apps have.
const accentKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\Accent`

// accentColor is the accent color the user chose in Windows, and Windows' own
// shades of it for controls in the light, and in the dark (Launch.accent, in
// app-protocol.d.ts); or "", for the console's own. A browser's window has it too, so this isn't
// Wails' GetAccentColor, which a build may be without.
func accentColor() string {
	key, err := registry.OpenKey(registry.CURRENT_USER, accentKey, registry.QUERY_VALUE)
	if err != nil {
		log.Printf("no accent color from Windows: %v", err)
		return ""
	}
	defer key.Close()
	// Red, green, blue and one more for each: three lighter shades, the
	// accent color itself, and the darker ones.
	shades, _, err := key.GetBinaryValue("AccentPalette")
	if err != nil || len(shades) < 20 {
		log.Printf("no accent color from Windows: %d bytes of shades, %v", len(shades), err)
		return ""
	}
	shade := func(i int) string { return fmt.Sprintf("rgb(%d,%d,%d)", shades[4*i], shades[4*i+1], shades[4*i+2]) }
	return shade(3) + " " + shade(4) + " " + shade(1) // WinUI's SystemAccentColor, its Dark1 and Light2
}

// watchAccent calls changed with each accent color the user chooses from now
// on. It waits on the registry, where accentColor reads it: Wails has an
// event for light and dark, but not for this.
func watchAccent(changed func(color string)) {
	// A thread that ends ends its wait.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	key, err := registry.OpenKey(registry.CURRENT_USER, accentKey, registry.NOTIFY)
	if err != nil {
		log.Printf("not watching the accent color: %v", err)
		return
	}
	defer key.Close()
	last := accentColor()
	for {
		if err := win.RegNotifyChangeKeyValue(win.Handle(key), false, win.REG_NOTIFY_CHANGE_LAST_SET, 0, false); err != nil {
			log.Printf("no longer watching the accent color: %v", err)
			return
		}
		if color := accentColor(); color != "" && color != last {
			last = color
			changed(color)
		}
	}
}
