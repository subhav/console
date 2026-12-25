package session

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A Source is something about the shell's state worth showing, beside its
// folder, while it's so: the git branch, or the venv or conda environment a
// command activated, say. It's data, so the list could also come from a file.
type Source struct {
	Name string `json:"name"`           // what it is, shown on hover
	Icon string `json:"icon,omitempty"` // as protocol.Shown's
	// Where it comes from, one of:
	Env     string `json:"env,omitempty"`     // a variable, as the shell has it
	Builtin string `json:"builtin,omitempty"` // a built-in: "git-branch" (see findRepo)
	// A command, run by sh in the shell's folder in the background, after
	// each command and with the shell's PATH: the first line it writes.
	Run string `json:"run,omitempty"`
	// Only in a repo of this kind (see findRepo): "jj" or "git".
	VCS string `json:"vcs,omitempty"`
	// How the value is shown: "" as it is; "base", its last path element
	// that isn't hidden (a project's .venv shows the project); "name", the
	// status's name, while there is a value.
	Show string   `json:"show,omitempty"`
	Hide []string `json:"hide,omitempty"` // values not worth showing
}

// Statuses are the ones shown. VS Code's setting for the prompt has their
// names (vscode/package.json).
var Statuses = []Source{
	{Name: "git", Icon: "vcs", VCS: "git", Builtin: "git-branch"},
	// Not snapshotting the working copy, as other jj commands do: that's
	// slow, and writes.
	{Name: "jj", Icon: "vcs", VCS: "jj", Run: `jj log --ignore-working-copy --no-graph --color=never -r @ -T 'separate(" ", change_id.shortest(), bookmarks)'`},
	{Name: "venv", Icon: "python", Env: "VIRTUAL_ENV", Show: "base"},
	// conda may start every shell in base.
	{Name: "conda", Icon: "python", Env: "CONDA_DEFAULT_ENV", Hide: []string{"base"}},
	{Name: "nix", Icon: "nix", Env: "IN_NIX_SHELL", Show: "name"}, // nix-shell, nix develop
	{Name: "container", Icon: "container", Env: "CONTAINER_ID"},   // toolbox, distrobox
}

// statusVars are the variables the shell reports: for Statuses, and PATH,
// for the commands they run.
func statusVars() []string {
	vars := []string{"PATH"}
	for _, st := range Statuses {
		if st.Env != "" {
			vars = append(vars, st.Env)
		}
	}
	return vars
}

// shown says the statuses for the shell's variables, the repo it's in and
// what their commands said, in Statuses' order, leaving out those with
// nothing to say.
func shown(vars map[string]string, r repo, ran map[string]string) []protocol.Shown {
	out := []protocol.Shown{}
	for _, st := range Statuses {
		if st.VCS != "" && st.VCS != r.vcs {
			continue
		}
		var v string
		switch {
		case st.Env != "":
			v = vars[st.Env]
		case st.Builtin == "git-branch":
			v = r.branch
		case st.Run != "":
			v = ran[st.Name]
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
		out = append(out, protocol.Shown{Name: st.Name, Text: v, Icon: st.Icon})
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
