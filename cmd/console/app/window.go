package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Bounds is where a window of the app's own (nativeWindow) was on screen,
// and whether it was maximized: then the bounds are those it had before;
// and how far its page was zoomed (1: not), if it was. It keeps them as it
// closes, for the next.
type Bounds struct {
	X         int     `json:"x"`
	Y         int     `json:"y"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Maximized bool    `json:"maximized,omitempty"`
	Zoom      float64 `json:"zoom,omitempty"`
}

// defaultWindowFile is where the last window's bounds are kept.
func defaultWindowFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "raggedy-console", "window.json")
}

func (b Bounds) valid() bool {
	return b.Width >= 200 && b.Height >= 150 && b.Width <= 20000 && b.Height <= 20000
}

// loadWindow returns the last window's bounds, if there are any.
func loadWindow(path string) (Bounds, bool) {
	var b Bounds
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &b) != nil {
		return Bounds{}, false
	}
	if b.Zoom < 0.25 || b.Zoom > 5 {
		b.Zoom = 0
	}
	if !b.valid() {
		// Its zoom still holds.
		return Bounds{Zoom: b.Zoom}, false
	}
	return b, true
}

// saveWindow keeps a window's bounds for the next one. It writes a
// new file and renames it into place, so a crash never leaves half a file.
func saveWindow(path string, b Bounds) error {
	if !b.valid() {
		return fmt.Errorf("unlikely window bounds %v", b)
	}
	if path == "" {
		return fmt.Errorf("no config directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.Marshal(b)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
