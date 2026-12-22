package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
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

// zoomLevels are the ones Edge's keys step through.
var zoomLevels = []float64{0.25, 0.33, 0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3, 4, 5}

// zoomed is the zoom after a key: the next level "in" or "out" from this
// one, which may be between two (Ctrl-wheel), or for "reset", 1.
func zoomed(zoom float64, key string) float64 {
	const near = 0.005 // the same level, but for rounding
	if zoom <= 0 {
		zoom = 1 // not known
	}
	switch key {
	case "in":
		for _, level := range zoomLevels {
			if level > zoom+near {
				return level
			}
		}
		return zoomLevels[len(zoomLevels)-1]
	case "out":
		for _, level := range slices.Backward(zoomLevels) {
			if level < zoom-near {
				return level
			}
		}
		return zoomLevels[0]
	}
	return 1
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

// shown are the app's own windows, by the sessions each shows.
type shown struct {
	mu      sync.Mutex
	windows map[string]raiser
}

// A raiser is a window that can be brought to the front, showing a session
// it has.
type raiser interface{ Raise(session string) }

// set says window w shows these sessions, and no others.
func (s *shown) set(w raiser, sessions []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.windows, func(_ string, other raiser) bool { return other == w })
	if s.windows == nil {
		s.windows = map[string]raiser{}
	}
	for _, id := range sessions {
		if id != "" {
			s.windows[id] = w
		}
	}
}

// ids are the sessions they show.
func (s *shown) ids() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.AppendSeq([]string{}, maps.Keys(s.windows))
}

// raise brings the window that shows a session to the front, if one does.
func (s *shown) raise(session string) bool {
	s.mu.Lock()
	w, ok := s.windows[session]
	s.mu.Unlock()
	if ok {
		w.Raise(session)
	}
	return ok
}

// overTabs reports whether a place on the screen is over the tabs at the top
// of a window there, or near enough.
func (b Bounds) overTabs(x, y int) bool {
	const height = 90 // with the bar's
	return x >= b.X && x < b.X+b.Width && y >= b.Y && y < b.Y+height
}
