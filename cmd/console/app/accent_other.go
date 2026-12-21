//go:build !windows

package app

// accentColor is "", for the console's own: only Windows' is read.
func accentColor() string { return "" }
