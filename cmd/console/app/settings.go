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
	"strings"
	"sync"
)

// settingsFile is the user's settings: a JSON object, which they may edit. What's
// in it is the page's to know (web/src/app/settings.js), but for appSettings.
type settingsFile struct {
	path string // "" for nowhere
	mu   sync.Mutex
	// used have the app do as they say, each time a page asks for them.
	used []func(appSettings)
}

// appSettings are the settings that the app itself uses, for what it does before
// a page has loaded, or after it has closed. A setting that's missing or invalid
// is empty, which means the default. (The page tells the user what's invalid.)
type appSettings struct {
	Appearance   string // "light" or "dark", if not the system's
	Host         string // where windows open, as shortcuts name one
	KeepSessions string // "always", "remote" for only other hosts', or "" for never
	Experiments  []string
	PhoneAddress string // the https address that phones use: see phone.go
	Shortcuts    []shortcut
	sessionDefaults
}

// sessionDefaults are the settings for new sessions, used where nothing more
// specific was asked for: see Relay.startMessage.
type sessionDefaults struct {
	Folder     string
	Shell      oneOrMore // the first that the host has
	KeepOutput int
	KeepClosed int
}

// oneOrMore is a string in JSON, or a list of them.
type oneOrMore []string

func (o *oneOrMore) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*o = oneOrMore{one}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(o))
}

// app reads the file, and returns the settings that the app uses.
func (f *settingsFile) app() appSettings {
	set, _ := f.read()
	return parseAppSettings(set)
}

// parseAppSettings picks out the settings that the app uses, and checks them.
// The page checks them too (settingsOf, in web/src/app/settings.js), and must agree:
// both are tested with the examples in web/test/shared/settings.json.
func parseAppSettings(set map[string]json.RawMessage) appSettings {
	return appSettings{
		Appearance:   validSetting(set, "appearance", isOneOf("light", "dark")),
		Host:         validSetting(set, "host", isHost),
		KeepSessions: validSetting(set, "keepSessions", isOneOf("remote", "always")),
		Experiments:  validSetting[[]string](set, "experiments", nil),
		PhoneAddress: validSetting[string](set, "phoneAddress", nil),
		Shortcuts:    validSetting(set, "shortcuts", areShortcuts),
		sessionDefaults: sessionDefaults{
			Folder:     validSetting[string](set, "folder", nil),
			Shell:      validSetting[oneOrMore](set, "shell", nil),
			KeepOutput: int(validSetting(set, "keepOutput", isWholeBetween(1, 4096))),
			KeepClosed: int(validSetting(set, "keepClosed", isWholeBetween(1, 1440))),
		},
	}
}

// validSetting returns the named setting, or T's zero value if it's missing, of
// another type, or not valid. A nil valid accepts any T.
func validSetting[T any](set map[string]json.RawMessage, name string, valid func(T) bool) T {
	var value, zero T
	if err := json.Unmarshal(set[name], &value); err != nil {
		return zero
	}
	if valid != nil && !valid(value) {
		return zero
	}
	return value
}

func isOneOf(allowed ...string) func(string) bool {
	return func(value string) bool { return slices.Contains(allowed, value) }
}

// isHost accepts what ssh wouldn't take for an option, or for more than a host.
func isHost(name string) bool {
	return !strings.HasPrefix(name, "-") && !strings.ContainsAny(name, " \t\r\n")
}

// isWholeBetween accepts whole numbers from min to max. It takes a float64, as
// JSON may write 8 as 8.0, which doesn't decode as an int.
func isWholeBetween(min, max float64) func(float64) bool {
	return func(value float64) bool { return value == math.Trunc(value) && value >= min && value <= max }
}

// keeps reports whether a window's sessions go on as it closes.
func (s appSettings) keeps(remote bool) bool {
	return s.KeepSessions == "always" || s.KeepSessions == "remote" && remote
}

// experimentOn reports whether an experiment is on.
func (s appSettings) experimentOn(name string) bool { return slices.Contains(s.Experiments, name) }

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
		use(parseAppSettings(settings))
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
