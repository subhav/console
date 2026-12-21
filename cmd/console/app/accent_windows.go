package app

import (
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/w32"
	win "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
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

// watchAccent calls changed with each accent color the user chooses from now
// on. It waits on the registry, where accentColor reads it: Wails has an
// event for light and dark, but not for this.
func watchAccent(changed func(color string)) {
	// A thread that ends ends its wait.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.NOTIFY)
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
