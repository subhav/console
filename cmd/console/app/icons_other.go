//go:build !linux && !(darwin && purego && !nowails)

package app

import "io/fs"

// desktopIcons is the client's files as they are: Windows' icons are a font
// of its own, which the page has.
func desktopIcons(client fs.FS) fs.FS { return client }
