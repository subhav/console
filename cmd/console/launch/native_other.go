//go:build !windows

package launch

import "io/fs"

// nativeWindow opens no window of the launcher's own here: the console's
// window is a browser's (see openWindow).
func nativeWindow(client fs.FS, server, token, windowFile string) bool { return false }
