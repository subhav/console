package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
)

func socketPath(dir, id string) string { return filepath.Join(dir, id+".sock") }
func logPath(dir, id string) string    { return filepath.Join(dir, id+".log") }

// newID is a new session's ID.
func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var validID = regexp.MustCompile(`^[0-9a-f]{1,32}$`)

// dial connects to session id's socket.
func dial(id string) (net.Conn, error) {
	if !validID.MatchString(id) {
		return nil, fmt.Errorf("no session %q", id)
	}
	dir, err := socketDir()
	if err != nil {
		return nil, err
	}
	return net.Dial("unix", socketPath(dir, id))
}
