// What the app serves its pages: the client, the relay, and what they ask of
// the app.

package app

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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
	// phones are those that may connect, at phoneAt, or nil if none may
	// (phone.go).
	phones  *phones
	phoneAt *url.URL
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", serveClient(s.client))
	handlers := map[string]http.HandlerFunc{
		"/ws":           s.serveRelay,
		"GET /sessions": s.sessions.serveSessions,
		"GET /hosts":    s.sessions.serveHosts,
		"GET /ports":    s.sessions.servePorts,
		"POST /forward": s.sessions.serveForward,
		"GET /shown":    s.serveShown,
		"GET /build":    serveBuild,
		"POST /raise":   s.serveRaise,
		"POST /new":     s.serveNew,
		"POST /open":    s.serveOpen,
		"POST /vscode":  s.serveVSCode,
		"POST /bye":     s.serveBye,
	}
	if s.phones != nil {
		handlers["GET /phones"] = s.servePhoneList
		handlers["POST /pair"] = s.serveCode
		handlers["POST /unpair"] = s.serveUnpair
	}
	for path, handler := range handlers {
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

// serveRaise brings the window with a session to the front: only one of the
// app's own, as no page can raise another's in a browser.
func (s *server) serveRaise(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(s.sessions.shown.raise(r.URL.Query().Get("session")))
}

// serveShown serves the sessions the app's own windows show: raise can bring
// those to the front.
func (s *server) serveShown(w http.ResponseWriter, _ *http.Request) {
	json.NewEncoder(w).Encode(s.sessions.shown.ids())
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

// serveSessions serves the sessions running on a host, each as console sessions
// -json lists it, and the shells there.
func (h *hosts) serveSessions(w http.ResponseWriter, req *http.Request) {
	r, err := h.relay(req.URL.Query().Get("host"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	list, err := r.Sessions()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(list)
}

// A place is somewhere to run sessions, for a page to offer.
type place struct {
	Host string `json:"host"` // as pages name it
	Name string `json:"name"`
}

// serveHosts serves the places to run sessions that are known, for a page
// whose own run on ?host=: this machine (or WSL, on Windows), unless that's
// where they do, and the hosts ~/.ssh/config names.
func (h *hosts) serveHosts(w http.ResponseWriter, req *http.Request) {
	places := []place{}
	at := req.URL.Query().Get("host")
	if at != thisHost && (at != "" || h.config.SSH != "") {
		places = append(places, place{Host: thisHost, Name: localName(h.config)})
	}
	home, _ := os.UserHomeDir()
	if f, err := os.Open(filepath.Join(home, ".ssh", "config")); err == nil {
		defer f.Close()
		for _, name := range sshHosts(bufio.NewScanner(f)) {
			places = append(places, place{Host: name, Name: name})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(places)
}

// guard admits requests that have the token (?token=) and name a loopback
// host, which defeats DNS rebinding (where Origin and Host both name the
// attacker). It lets the page of a window of the app's own, which is from
// another origin, read the answers.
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
		if fromNative(r) {
			w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
		}
		next.ServeHTTP(w, r)
	})
}

// nativeOrigins are where a window of the app's own (native.go) has its
// page from, in-process: Wails', on Windows and elsewhere. They may connect,
// as well as the pages the app serves, with the token.
var nativeOrigins = []string{"http://wails.localhost", "wails://localhost"}

// fromNative reports whether a request is from the page of a window of the
// app's own.
func fromNative(r *http.Request) bool { return slices.Contains(nativeOrigins, r.Header.Get("Origin")) }

// serveClient serves the client's files, to be checked for changes each time:
// with -web_dir, they change as they're edited.
func serveClient(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})
}
