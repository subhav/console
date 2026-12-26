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

// Bounds is where a window of the app's own (native.go) was on screen, and the
// size of its consoles' text, in px, if the user has changed it. They're kept as it
// closes, for the next. If it was maximized, its place is the one it had before.
type Bounds struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized,omitempty"`
	Text      int  `json:"text,omitempty"`
}

// windowFile is where the last window's bounds are kept, or "" for nowhere.
func windowFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "raggedy-console", "window.json")
}

func (b Bounds) valid() bool {
	return b.Width >= 200 && b.Height >= 150 && b.Width <= 20000 && b.Height <= 20000
}

// overTabs reports whether a place on the screen is over the tabs at the top
// of a window there, or near enough.
func (b Bounds) overTabs(x, y int) bool {
	const height = 90 // with the bar's
	return x >= b.X && x < b.X+b.Width && y >= b.Y && y < b.Y+height
}

// loadWindow returns the last window's bounds, if there are any.
func loadWindow(path string) (Bounds, bool) {
	var b Bounds
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &b) != nil {
		return Bounds{}, false
	}
	if !b.valid() {
		// Its text still holds.
		return Bounds{Text: b.Text}, false
	}
	return b, true
}

// saveWindow keeps a window's bounds for the next one.
func saveWindow(path string, b Bounds) error {
	if !b.valid() {
		return fmt.Errorf("unlikely window bounds %v", b)
	}
	if path == "" {
		return fmt.Errorf("no config directory")
	}
	data, _ := json.Marshal(b)
	return writeFile(path, data, 0o644)
}

// writeFile writes a file of the app's own, in a folder that may not be there
// yet. It writes a new file and renames it into place, so a crash never leaves
// half a file.
func writeFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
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

// has reports whether one shows a session.
func (s *shown) has(session string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.windows[session]
	return ok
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
