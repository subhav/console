package app

import (
	"runtime/debug"
	"testing"
)

func TestBuildOf(t *testing.T) {
	got := buildOf([]debug.BuildSetting{{Key: "GOOS", Value: "linux"}, {Key: "vcs.revision", Value: "abc"}, {Key: "vcs.time", Value: "2026-01-02T03:04:05Z"}, {Key: "vcs.modified", Value: "true"}})
	if want := (build{"abc", "2026-01-02T03:04:05Z", true}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := buildOf(nil); got != (build{}) {
		t.Errorf("without a commit: %+v", got)
	}
}
