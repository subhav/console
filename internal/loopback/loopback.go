// Package loopback serves the console's client, and what its pages ask
// for, on a loopback address: to pages from this machine that have the
// per-launch token. Both the server and the launcher serve this way.
package loopback

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"io/fs"
	"net"
	"net/http"
	"strings"
)

// NewToken returns a random per-launch secret. Any web page can send
// requests to localhost, so what a page asks for requires this token, as
// well as the Origin check that websocket.Accept does by default.
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Guard admits requests that have the token (?token=) and name a loopback
// host, which defeats DNS rebinding (where Origin and Host both name the
// attacker).
func Guard(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		switch strings.Trim(host, "[]") {
		case "localhost", "127.0.0.1", "::1":
		default:
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		got := r.URL.Query().Get("token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Client serves the client's files, to be checked for changes each time:
// with -web_dir, they change as they're edited.
func Client(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})
}
