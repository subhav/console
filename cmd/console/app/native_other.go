//go:build nowails || !(windows || (purego && (linux || darwin)))

package app

import (
	"io/fs"
	"net/url"
)

// nativeWindow opens no window of the app's own in this build: the console's
// window is a browser's (see openWindow, and native.go).
func nativeWindow(client fs.FS, server string, launch url.Values, windowFile string, shown *shown) bool {
	return false
}
