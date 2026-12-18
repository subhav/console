//go:build !windows

package launch

// nativeWindow opens no window of the launcher's own here: the console's
// window is a browser's (see openWindow).
func nativeWindow(server, token, windowFile string, done <-chan struct{}) bool { return false }
