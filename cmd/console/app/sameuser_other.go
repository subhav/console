//go:build !linux

package app

import "net"

// sameUser is for Linux: see sameuser_linux.go. On Windows, other users
// can't see the token.
//
// TODO: on macOS, they can, on the command line of the browser that opens a
// window.
func sameUser(ln net.Listener, others ...int) net.Listener { return ln }
