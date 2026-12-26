// What the app serves its pages: the client, the relay, and what they ask of
// the app.

package app

import (
	"crypto/subtle"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
)

// A server serves the app's pages.
type server struct {
	sessions *hosts
	client   fs.FS
	// token is a secret of this launch's, which what a page asks for
	// requires: any web page can send requests to localhost. (The Origin
	// check that websocket.Accept does by default is besides.)
	token string
	open  windows // a browser's
	// openPage opens another browser's window, with what a page asks for.
	openPage func(asked string)
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", serveClient(s.client))
	for path, handler := range map[string]http.HandlerFunc{
		"/ws":        s.serveRelay,
		"POST /new":  s.serveNew,
		"POST /open": s.serveOpen,
		"POST /bye":  s.serveBye,
	} {
		mux.Handle(path, guard(s.token, handler))
	}
	return mux
}

func (s *server) serveRelay(w http.ResponseWriter, r *http.Request) {
	relay, err := s.sessions.relay(r.URL.Query().Get("host"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.open.add()
	defer s.open.remove()
	relay.ServeHTTP(w, r)
}

func (s *server) serveNew(w http.ResponseWriter, r *http.Request) {
	s.openPage(body(r))
	w.WriteHeader(http.StatusNoContent)
}

// serveOpen opens a web page a program asked to open (through $BROWSER), for
// a browser's window, which can't open one itself without a click; or an
// address from a link's menu.
func (s *server) serveOpen(w http.ResponseWriter, r *http.Request) {
	if !openAddress(body(r)) {
		http.Error(w, "only web pages and email addresses open", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveBye is told by a browser's window that it's going (closed, reloaded).
func (s *server) serveBye(w http.ResponseWriter, _ *http.Request) {
	s.open.goodbye()
	w.WriteHeader(http.StatusNoContent)
}

func body(r *http.Request) string {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	return string(b)
}

// guard admits requests that have the token (?token=) and name a loopback
// host, which defeats DNS rebinding (where Origin and Host both name the
// attacker).
func guard(token string, next http.Handler) http.Handler {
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

// serveClient serves the client's files, to be checked for changes each time:
// with -web_dir, they change as they're edited.
func serveClient(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})
}
