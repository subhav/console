//go:build !linux

package app

import "io/fs"

// These are for Linux: see desktop_linux.go, accent_linux.go and icons_linux.go.

func gtk3Look() bool { return false }

func highContrast() bool { return false }

func desktopIcons(client fs.FS) fs.FS { return client }
