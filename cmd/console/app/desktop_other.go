//go:build !linux

package app

// gtk3 is for Linux: see desktop_linux.go.
func gtk3() bool { return false }
