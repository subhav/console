// Package host is what a client is told and may ask of the host it's connected
// to, whatever else its connection is for: about the user's desktop and editor
// there, and to open and read files.
package host

import (
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// About is what a client is told of the host. It's looked for once: on WSL
// the PATH has Windows' folders, which are slow to look for an editor in.
var About = sync.OnceValue(func() protocol.Host {
	home, _ := os.UserHomeDir()
	h := protocol.Host{Name: remoteName(), Home: home, Desktop: hasDesktop(), Scripts: scripts()}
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

// Open opens a file, and tells the client if it doesn't. The application may
// take a while to start.
func Open(r protocol.Open, send func(protocol.Update)) {
	err := openFile(r)
	if p, ok := errors.AsType[*programError](err); ok {
		send(protocol.Program{URI: r.URI, Path: p.path})
	} else if err != nil {
		send(protocol.Error{Message: err.Error()})
	}
}

// Read sends the client a file.
func Read(r protocol.Read, send func(protocol.Update)) {
	text, err := readFile(r.URI)
	u := protocol.File{Answers: protocol.Answers{Req: r.Req}, Data: text}
	if err != nil {
		u.Message = err.Error()
	}
	send(u)
}
