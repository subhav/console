package session

import (
	"path/filepath"
	"strings"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A source is something about the shell's state worth showing, beside its
// folder, while it's so: the git branch, or the venv or conda environment a
// command activated, say.
type source struct {
	name string // what it is, shown on hover
	icon string // as protocol.Shown's
	// Where it comes from, one of:
	env    string // a variable, as the shell has it
	branch bool   // the branch findRepo found
	// A command, run by sh in the shell's folder in the background, after
	// each command and with the shell's PATH: the first line it writes.
	run string
	// Only in a repo of this kind (see findRepo): "jj" or "git".
	vcs string
	// How the value is shown: "" as it is; "base", its last path element
	// that isn't hidden (a project's .venv shows the project); "name", the
	// source's name, while there is a value.
	show string
	hide string // a value not worth showing
}

// statuses are the ones shown. VS Code's setting for the prompt has their
// names (vscode/package.json).
var statuses = []source{
	{name: "git", icon: "vcs", vcs: "git", branch: true},
	// Not snapshotting the working copy, as other jj commands do: that's
	// slow, and writes.
	{name: "jj", icon: "vcs", vcs: "jj", run: `jj log --ignore-working-copy --no-graph --color=never -r @ -T 'separate(" ", change_id.shortest(), bookmarks)'`},
	{name: "venv", icon: "python", env: "VIRTUAL_ENV", show: "base"},
	// conda may start every shell in base.
	{name: "conda", icon: "python", env: "CONDA_DEFAULT_ENV", hide: "base"},
	{name: "nix", icon: "nix", env: "IN_NIX_SHELL", show: "name"}, // nix-shell, nix develop
	{name: "container", icon: "container", env: "CONTAINER_ID"},   // toolbox, distrobox
}

// statusVars are the variables the shell reports: for statuses, and PATH,
// for the commands they run.
func statusVars() []string {
	vars := []string{"PATH"}
	for _, st := range statuses {
		if st.env != "" {
			vars = append(vars, st.env)
		}
	}
	return vars
}

// shown says the statuses for the shell's variables, the repo it's in and
// what their commands said, in statuses' order, leaving out those with
// nothing to say.
func shown(vars map[string]string, r repo, ran map[string]string) []protocol.Shown {
	out := []protocol.Shown{}
	for _, st := range statuses {
		if st.vcs != "" && st.vcs != r.vcs {
			continue
		}
		var v string
		switch {
		case st.env != "":
			v = vars[st.env]
		case st.branch:
			v = r.branch
		case st.run != "":
			v = ran[st.name]
		}
		if v == "" || v == st.hide {
			continue
		}
		switch st.show {
		case "base":
			v = base(v)
		case "name":
			v = st.name
		}
		out = append(out, protocol.Shown{Name: st.name, Text: v, Icon: st.icon})
	}
	return out
}

// RepoStatus says what's shown of the repo that dir is in, for what has no shell
// there, as an agent hasn't. run has a command run there, and returns what it
// wrote.
func RepoStatus(dir string, run func(command string) string) []protocol.Shown {
	r, ran := findRepo(dir), map[string]string{}
	for _, st := range statuses {
		if st.run != "" && st.vcs == r.vcs {
			ran[st.name] = run(st.run)
		}
	}
	return shown(nil, r, ran)
}

// base is a path's last element that isn't hidden, or its last.
func base(path string) string {
	elems := strings.Split(filepath.ToSlash(filepath.Clean(path)), "/")
	for i := len(elems) - 1; i >= 0; i-- {
		if e := elems[i]; e != "" && !strings.HasPrefix(e, ".") {
			return e
		}
	}
	return filepath.Base(path)
}
