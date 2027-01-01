// Package host is what a client is told of the host it's connected to, as of the
// user's desktop and editor there; and what the app may ask of it: to open and
// read files.
package host

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// About is what a client is told of the host. It's looked for once: on WSL
// the PATH has Windows' folders, which are slow to look for an editor in.
var About = sync.OnceValue(func() protocol.Host {
	home, _ := os.UserHomeDir()
	h := protocol.Host{Name: remoteName(), Home: filepath.ToSlash(home), Desktop: hasDesktop(), Scripts: scripts()}
	if h.Desktop {
		if e := findEditor(); e != nil {
			h.Editor = e.name
		}
	}
	return h
})

// remoteName is this machine's name, if the user is at another, here over
// ssh; or "" if they're at this one.
func remoteName() string {
	if os.Getenv("SSH_CONNECTION") == "" {
		return ""
	}
	name, _ := os.Hostname()
	name, _, _ = strings.Cut(name, ".")
	return name
}
