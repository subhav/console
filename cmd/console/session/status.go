package session

import (
	"path/filepath"
	"slices"
	"strings"
)

// A Status is something about the shell's state worth showing, on the right
// of the status bar, while it's so: the git branch, or the venv or conda
// environment a command activated, say. It's data, so the list could also
// come from a file.
type Status struct {
	Name string `json:"name"`          // what it is, shown on hover
	Env  string `json:"env,omitempty"` // the variable that says, in the shell
	// Or what the shell's directory says: "branch", the git branch it's
	// on (see findRepo).
	Dir string `json:"dir,omitempty"`
	// How the variable's value is shown: "" as it is; "base", its last
	// path element that isn't hidden (a project's .venv shows the
	// project); "name", the status's name, while the variable is set.
	Show string   `json:"show,omitempty"`
	Hide []string `json:"hide,omitempty"` // values not worth showing
}

// Statuses are the ones shown.
var Statuses = []Status{
	{Name: "git", Dir: "branch"},
	{Name: "venv", Env: "VIRTUAL_ENV", Show: "base"},
	// conda may start every shell in base.
	{Name: "conda", Env: "CONDA_DEFAULT_ENV", Hide: []string{"base"}},
	{Name: "nix", Env: "IN_NIX_SHELL", Show: "name"}, // nix-shell, nix develop
	{Name: "container", Env: "CONTAINER_ID"},         // toolbox, distrobox
}

// Shown is a status as the client shows it.
type Shown struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// statusVars are the variables the shell reports, for Statuses.
func statusVars() []string {
	var vars []string
	for _, st := range Statuses {
		if st.Env != "" {
			vars = append(vars, st.Env)
		}
	}
	return vars
}

// shown says the statuses for the shell's variables and the repo it's in,
// in Statuses' order, leaving out those with nothing to say.
func shown(vars map[string]string, r repo) []Shown {
	out := []Shown{}
	for _, st := range Statuses {
		v := vars[st.Env]
		if st.Dir == "branch" {
			v = r.branch
		}
		if v == "" || slices.Contains(st.Hide, v) {
			continue
		}
		switch st.Show {
		case "base":
			v = base(v)
		case "name":
			v = st.Name
		}
		out = append(out, Shown{Name: st.Name, Text: v})
	}
	return out
}

// base is a path's last element that isn't hidden, or its last.
func base(path string) string {
	elems := strings.Split(filepath.Clean(path), "/")
	for i := len(elems) - 1; i >= 0; i-- {
		if e := elems[i]; e != "" && !strings.HasPrefix(e, ".") {
			return e
		}
	}
	return filepath.Base(path)
}
