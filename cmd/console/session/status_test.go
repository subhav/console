package session

import (
	"reflect"
	"testing"
)

func TestShown(t *testing.T) {
	got := shown(map[string]string{
		"VIRTUAL_ENV":       "/home/me/project/.venv",
		"CONDA_DEFAULT_ENV": "base", // hidden
		"IN_NIX_SHELL":      "impure",
		"CONTAINER_ID":      "",
	}, repo{root: "/home/me/project", branch: "main"}, map[string]string{"jj": "kx main"})
	want := []Shown{{Name: "git", Text: "main"}, {Name: "jj", Text: "kx main"}, {Name: "venv", Text: "project"}, {Name: "nix", Text: "nix"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := shown(map[string]string{"CONDA_DEFAULT_ENV": "ml"}, repo{}, nil); !reflect.DeepEqual(got, []Shown{{Name: "conda", Text: "ml"}}) {
		t.Errorf("conda: %v", got)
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
