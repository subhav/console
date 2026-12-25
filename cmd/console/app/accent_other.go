//go:build !windows && !linux && !(darwin && purego && !nowails)

package app

// accentColor is "": a Mac says it to an app of its own (accent_darwin.go),
// and there's none without Wails.
func accentColor() string { return "" }

func watchAccent(changed func(color string)) {}
