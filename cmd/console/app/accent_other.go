//go:build !windows && !linux

package app

// accentColor is "": on a Mac, the page has the user's from CSS (AccentColor:
// see web/static/platform/mac.css).
func accentColor() string { return "" }

func watchAccent(changed func(color string)) {}
