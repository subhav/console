//go:build unix

// Package termios gets and sets a terminal's modes, by the requests each
// system has for it.
package termios

import "golang.org/x/sys/unix"

// Get is the modes of the terminal fd is (either end of a pty).
func Get(fd int) (*unix.Termios, error) { return unix.IoctlGetTermios(fd, get) }

// Set sets the modes of the terminal fd is, at once. By a pty's master, on
// macOS, that loses output not yet read from it.
func Set(fd int, tio *unix.Termios) error { return unix.IoctlSetTermios(fd, set, tio) }
