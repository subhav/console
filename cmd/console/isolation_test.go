//go:build !windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/raggedy/console/cmd/console/app"
	"github.com/raggedy/console/cmd/console/server"
	"github.com/raggedy/console/cmd/console/session/protocol"
)

const module = "github.com/raggedy/console/"

// The app and the server share a binary, but nothing else: the app reaches
// a server only through its stdin and stdout, which may be on another
// machine, and the server, which may run there, carries none of the app.
// So the app imports nothing of this module's, and the server none of what
// serves the client or shows it.
func TestIsolation(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		// With windows of its own: see app/native.go.
		for _, dep := range deps(t, goos, "./app", "-tags=purego") {
			if strings.HasPrefix(dep, module) && !strings.HasPrefix(dep, module+"cmd/console/app") {
				t.Errorf("GOOS=%s: the app imports %s: the server's, or another part of the console's", goos, dep)
			}
		}
	}
	// nowails leaves out Wails, even with purego.
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, dep := range deps(t, goos, ".", "-tags=purego,nowails") {
			if strings.HasPrefix(dep, "github.com/wailsapp/") || dep == "github.com/ebitengine/purego" {
				t.Errorf("GOOS=%s, with nowails: the console imports %s", goos, dep)
			}
		}
	}
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, dep := range deps(t, goos, "./server") {
			switch {
			case dep == "net/http",
				strings.HasPrefix(dep, "github.com/coder/websocket"),
				strings.HasPrefix(dep, "github.com/wailsapp/"),
				dep == module+"web",
				dep == module+"cmd/console/app":
				t.Errorf("GOOS=%s: the server imports %s, which is the app's", goos, dep)
			}
		}
	}
	// The app's copy of the protocol's version, which it checks in hello.
	if app.Version != protocol.Version {
		t.Errorf("the app speaks protocol version %d, and the session %d", app.Version, protocol.Version)
	}
	if app.MuxVersion != server.MuxVersion {
		t.Errorf("the app speaks -mux's protocol version %d, and the server %d", app.MuxVersion, server.MuxVersion)
	}
}

// deps is what pkg imports, directly or not, built for goos.
func deps(t *testing.T, goos, pkg string, flags ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append(append([]string{"list", "-deps"}, flags...), pkg)...)
	cmd.Env = append(os.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %s, GOOS=%s: %v", pkg, goos, err)
	}
	return strings.Fields(string(out))
}
