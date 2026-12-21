//go:build !windows

package app

import (
	"io/fs"
	"net/url"
)

// nativeWindow opens no window of the app's own here: the console's
// window is a browser's (see openWindow).
func nativeWindow(client fs.FS, server string, launch url.Values, windowFile string, shown *shown) bool {
	return false
}
