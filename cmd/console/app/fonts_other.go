//go:build !linux && !windows && !(darwin && purego && !nowails)

package app

// monoFonts aren't known without the system's libraries: those that a build for a
// browser leaves out.
func monoFonts() []string { return nil }
