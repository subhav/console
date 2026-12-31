package app

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"sync"
)

// folderFile has the folders the user has run commands in, on any host, the
// last first. It's the app's, and not each host's, to offer them from any window.
type folderFile struct {
	path string // "" for nowhere
	mu   sync.Mutex
}

// A usedFolder is one of them.
type usedFolder struct {
	Host string `json:"host"` // what pages call it (place.To)
	Dir  string `json:"dir"`  // with home as ~
}

// maxUsed is how many are kept for a host.
const maxUsed = 50

// read returns them: none, if there's no file yet, or it's of no use.
func (f *folderFile) read() []usedFolder {
	used := []usedFolder{}
	if data, err := os.ReadFile(f.path); err == nil {
		json.Unmarshal(data, &used)
	}
	return used
}

// use puts one first.
func (f *folderFile) use(folder usedFolder) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.write(append([]usedFolder{folder}, without(f.read(), folder)...))
}

// forget takes one out.
func (f *folderFile) forget(folder usedFolder) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.write(without(f.read(), folder))
}

func without(used []usedFolder, folder usedFolder) []usedFolder {
	return slices.DeleteFunc(used, func(u usedFolder) bool { return u == folder })
}

// write keeps the first maxUsed of each host's.
func (f *folderFile) write(used []usedFolder) error {
	n := map[string]int{}
	used = slices.DeleteFunc(used, func(u usedFolder) bool {
		n[u.Host]++
		return n[u.Host] > maxUsed
	})
	data, err := json.Marshal(used)
	if err != nil {
		return err
	}
	return writeConfig(f.path, append(data, '\n'), 0o600)
}

func (f *folderFile) serve(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(f.read())
}

// serveUse is told of one a command was run in; or with ?forget, one that's gone.
func (f *folderFile) serveUse(w http.ResponseWriter, r *http.Request) {
	var folder usedFolder
	err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&folder)
	if err != nil || folder.Dir == "" {
		http.Error(w, "no folder given", http.StatusBadRequest)
		return
	}
	change := f.use
	if r.URL.Query().Has("forget") {
		change = f.forget
	}
	if err := change(folder); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
