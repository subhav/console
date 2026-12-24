//go:build !linux

package app

import (
	"io/fs"
	"net/url"
)

// These are for Linux: see desktop_linux.go and icons_linux.go.

func desktopLook(launch url.Values) {}

func desktopIcons(client fs.FS) fs.FS { return client }
