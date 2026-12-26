//go:build !linux

package app

import "net/url"

// desktopLook is for Linux: see desktop_linux.go.
func desktopLook(launch url.Values) {}
