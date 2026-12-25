//go:build purego && !nowails

package app

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

// On a Mac, that every symbol is there and drawn, and served in place of ours.
func TestSymbols(t *testing.T) {
	client := fstest.MapFS{}
	for file := range symbolNames {
		client["static/icons/"+file] = &fstest.MapFile{Data: []byte("ours")}
	}
	files := desktopIcons(client)
	for file, name := range symbolNames {
		if data, err := fs.ReadFile(files, "static/icons/"+file); err != nil || len(data) < 300 {
			t.Errorf("%s: %d bytes, %v", name, len(data), err)
		}
	}
	if accentColor() == "" {
		t.Error("no accent color")
	}
}
