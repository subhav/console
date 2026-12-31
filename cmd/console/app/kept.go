package app

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"sync"
)

// A keptList is one that the app keeps for the address to offer, on any host and
// from any window, such as of the folders used lately. It's not the user's to edit.
type keptList[T any] struct {
	path string // "" for nowhere
	mu   sync.Mutex
}

// read returns it: empty, if there's no file yet, or it's of no use.
func (l *keptList[T]) read() []T {
	list := []T{}
	if data, err := os.ReadFile(l.path); err == nil {
		json.Unmarshal(data, &list)
	}
	return list
}

// change has it be what to makes of it.
func (l *keptList[T]) change(to func([]T) []T) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	data, err := json.Marshal(to(l.read()))
	if err != nil {
		return err
	}
	return writeConfig(l.path, append(data, '\n'), 0o600)
}

func serveList[T any](w http.ResponseWriter, list []T) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(list)
}

// asked reads what a page says to change it by; if that can't be, it answers so.
func asked(w http.ResponseWriter, r *http.Request, what any) bool {
	err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(what)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
	return err == nil
}

// done answers that it's changed, or why not.
func done(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
