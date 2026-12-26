package app

import (
	"os"
	"path/filepath"
	"testing"
)

// With no bus, as over ssh -X, none is started, which would stay.
func TestNoBus(t *testing.T) {
	dir := t.TempDir()
	launched := filepath.Join(dir, "launched")
	if err := os.WriteFile(filepath.Join(dir, "dbus-launch"), []byte("#!/bin/sh\ntouch "+launched+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if color := accentColor(); color != "" {
		t.Errorf("an accent color with no bus: %s", color)
	}
	if fileExists(launched) {
		t.Error("it started a bus")
	}
}
