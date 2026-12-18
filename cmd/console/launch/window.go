package launch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Bounds is where an app window is on screen, in CSS pixels. Browsers keep
// an app window's size only some of the time, so app mode keeps it itself:
// the window reports its bounds as they change, and the next window is
// opened with them in its URL and moves itself there (see web/src/main.js).
// A window of the launcher's own (nativeWindow) keeps them as it closes,
// with whether it was maximized: then the bounds are those it had before.
type Bounds struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized,omitempty"`
}

// defaultWindowFile is where the last app window's bounds are kept.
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

// String is how the bounds go in the window's URL: x,y,width,height.
func (b Bounds) String() string {
	return fmt.Sprintf("%d,%d,%d,%d", b.X, b.Y, b.Width, b.Height)
}

// loadWindow returns the last app window's bounds, if there are any.
func loadWindow(path string) (Bounds, bool) {
	var b Bounds
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &b) != nil || !b.valid() {
		return Bounds{}, false
	}
	return b, true
}

// saveWindow keeps an app window's bounds for the next one. It writes a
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
