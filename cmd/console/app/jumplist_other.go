//go:build !windows

package app

// offerShortcuts is for Windows, whose taskbar has a menu for each app.
func offerShortcuts([]string) error { return nil }
