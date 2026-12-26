package session

import (
	"reflect"
	"testing"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

func TestShown(t *testing.T) {
	got := shown(map[string]string{
		"VIRTUAL_ENV":       "/home/me/project/.venv",
		"CONDA_DEFAULT_ENV": "base", // hidden
		"IN_NIX_SHELL":      "impure",
		"CONTAINER_ID":      "",
	}, repo{root: "/home/me/project", vcs: "git", branch: "main"}, map[string]string{"jj": "kx main"})
	// jj's left out: not in a jj repo.
	want := []protocol.Shown{{Name: "git", Text: "main", Icon: "vcs"}, {Name: "venv", Text: "project", Icon: "python"}, {Name: "nix", Text: "nix", Icon: "nix"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := shown(map[string]string{"CONDA_DEFAULT_ENV": "ml"}, repo{}, nil); !reflect.DeepEqual(got, []protocol.Shown{{Name: "conda", Text: "ml", Icon: "python"}}) {
		t.Errorf("conda: %v", got)
	}
	if got := shown(nil, repo{root: "/r", vcs: "jj"}, map[string]string{"jj": "kx main"}); !reflect.DeepEqual(got, []protocol.Shown{{Name: "jj", Text: "kx main", Icon: "vcs"}}) {
		t.Errorf("jj: %v", got)
	}
}

func TestBase(t *testing.T) {
	for path, want := range map[string]string{
		"/home/me/project/.venv":                                  "project",
		"/home/me/.cache/pypoetry/virtualenvs/project-AbC-py3.12": "project-AbC-py3.12",
		"/home/me/envs/ml/":                                       "ml",
		"/.venv":                                                  ".venv",
	} {
		if got := base(path); got != want {
			t.Errorf("base(%q) = %q, want %q", path, got, want)
		}
	}
}
