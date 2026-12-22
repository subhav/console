//go:build nowails || !(windows || (purego && (linux || darwin)))

package app

import "net/url"

// native is the app's own windows, which this build has none of: the
// console's window is a browser's (see openWindow, and native.go).
type native struct{}

func newNative(Config) *native { return nil }

func (*native) run(string, url.Values, *shown) {}
