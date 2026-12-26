//go:build !windows && !linux

package app

// accentColor is "": the console's own.
func accentColor() string { return "" }
