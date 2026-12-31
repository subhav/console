package app

import (
	"net/http"
	"slices"
)

// folderFile has the folders the user has run commands in, on any host, the
// last first.
type folderFile struct {
	keptList[usedFolder]
}

// A usedFolder is one of them.
type usedFolder struct {
	Host string `json:"host"` // what pages call it (place.To)
	Dir  string `json:"dir"`  // with home as ~
}

// maxUsed is how many are kept for a host.
const maxUsed = 50

// use puts one first.
func (f *folderFile) use(folder usedFolder) error {
	return f.change(func(used []usedFolder) []usedFolder {
		n := map[string]int{}
		return slices.DeleteFunc(append([]usedFolder{folder}, without(used, folder)...), func(u usedFolder) bool {
			n[u.Host]++
			return n[u.Host] > maxUsed
		})
	})
}

// forget takes one out.
func (f *folderFile) forget(folder usedFolder) error {
	return f.change(func(used []usedFolder) []usedFolder { return without(used, folder) })
}

func without(used []usedFolder, folder usedFolder) []usedFolder {
	return slices.DeleteFunc(used, func(u usedFolder) bool { return u == folder })
}

func (f *folderFile) serve(w http.ResponseWriter, _ *http.Request) {
	serveList(w, f.read())
}

// serveUse is told of one a command was run in; or with ?forget, one that's gone.
func (f *folderFile) serveUse(w http.ResponseWriter, r *http.Request) {
	var folder usedFolder
	if !asked(w, r, &folder) {
		return
	}
	if folder.Dir == "" {
		http.Error(w, "no folder given", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Has("forget") {
		done(w, f.forget(folder))
	} else {
		done(w, f.use(folder))
	}
}
