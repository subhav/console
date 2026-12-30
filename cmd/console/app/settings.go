package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
)

// settingsFile is the user's settings: a JSON object, which they may edit. What's
// in it is the page's to know (web/src/settings.js), but for appSettings.
type settingsFile struct {
	path string // "" for nowhere
	mu   sync.Mutex
	// used have the app do as they say, each time a page asks for them.
	used []func(appSettings)
}

// appSettings are the settings that the app goes by itself, as a page can't: it
// may not be there yet, or be gone. One that isn't set, or can't be what it
// says, is as usual, which is empty; that it can't be, a page says.
type appSettings struct {
	Appearance   string // "light" or "dark", if not the system's
	KeepSessions string // "always", or "remote" for other hosts', if not never
	Experiments  []string
	PhoneAddress string // that phones use the console at: see phone.go
	forSessions
}

// forSessions are those that a host is told of, for a new session: see usual,
// in server/mux.go.
type forSessions struct {
	Folder     string
	Shell      string
	KeepOutput int
	KeepClosed int
}

// app is the app's of what there is.
func (f *settingsFile) app() appSettings {
	set, _ := f.read()
	return appSettingsOf(set)
}

// appSettingsOf is the app's of those set. A page's settingsOf goes by the same
// (web/test/shared/settings.json has examples).
func appSettingsOf(set map[string]json.RawMessage) appSettings {
	return appSettings{
		Appearance:   setting(set, "appearance", oneOf("light", "dark")),
		KeepSessions: setting(set, "keepSessions", oneOf("remote", "always")),
		Experiments:  setting[[]string](set, "experiments", nil),
		PhoneAddress: setting[string](set, "phoneAddress", nil),
		forSessions: forSessions{
			Folder:     setting[string](set, "folder", nil),
			Shell:      setting[string](set, "shell", nil),
			KeepOutput: int(setting(set, "keepOutput", whole(1, 4096))),
			KeepClosed: int(setting(set, "keepClosed", whole(1, 1440))),
		},
	}
}

// setting is what's set for a name; or empty, if that's nothing, or it isn't a T
// that's valid. If valid is nil, any is.
func setting[T any](set map[string]json.RawMessage, name string, valid func(T) bool) T {
	var v, none T
	if json.Unmarshal(set[name], &v) != nil || valid != nil && !valid(v) {
		return none
	}
	return v
}

func oneOf(these ...string) func(string) bool {
	return func(v string) bool { return slices.Contains(these, v) }
}

// whole is for a whole number, which JSON may write as 8.0.
func whole(least, most float64) func(float64) bool {
	return func(v float64) bool { return v == math.Trunc(v) && v >= least && v <= most }
}

// keeps reports whether a window's sessions go on as it closes.
func (s appSettings) keeps(remote bool) bool {
	return s.KeepSessions == "always" || s.KeepSessions == "remote" && remote
}

// tries reports whether an experiment is on.
func (s appSettings) tries(name string) bool { return slices.Contains(s.Experiments, name) }

// read returns the settings there are: none, if there's no file yet.
func (f *settingsFile) read() (map[string]json.RawMessage, error) {
	settings := map[string]json.RawMessage{}
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return settings, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.path, err)
	}
	return settings, nil
}

// change sets those in changes, or takes out those that are null, and leaves
// the others. A file that can't be read is left as it is.
func (f *settingsFile) change(changes map[string]json.RawMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	settings, err := f.read()
	if err != nil {
		return err
	}
	for name, value := range changes {
		if string(value) == "null" {
			delete(settings, name)
		} else {
			settings[name] = value
		}
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return writeConfig(f.path, append(data, '\n'), 0o644)
}

// serve serves the settings, or with POST, changes them.
func (f *settingsFile) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var changes map[string]json.RawMessage
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&changes); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := f.change(changes); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	settings, err := f.read()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for _, use := range f.used {
		use(appSettingsOf(settings))
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(settings)
}

// serveOpen opens the file, in what the user has for such files.
func (f *settingsFile) serveOpen(w http.ResponseWriter, _ *http.Request) {
	var err error
	if !fileExists(f.path) {
		err = f.change(nil)
	}
	if err == nil {
		err = start(browserCommand(f.path, runtime.GOOS))
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("couldn't open %s: %v", f.path, err), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// configFile is where the app keeps a file of its own, or "" for nowhere.
func configFile(name string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "raggedy-console", name)
}

// writeConfig writes one. It writes a new file and renames it into place, so
// a crash never leaves half a file; if it's a link, as to a repository of the
// user's settings, where that leads.
func writeConfig(path string, data []byte, mode os.FileMode) error {
	if path == "" {
		return errors.New("no config directory")
	}
	if to, err := filepath.EvalSymlinks(path); err == nil {
		path = to
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
