// What the app serves its pages: the client, the relay, and what they ask of
// the app.

package app

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/coder/websocket"
)

// A server serves the app's pages.
type server struct {
	sessions *hosts
	client   fs.FS
	// token is a secret of this launch's, which what a page asks for
	// requires: any web page can send requests to localhost. (The Origin
	// check that websocket.Accept does by default is besides.)
	token    string
	open     windows // a browser's
	settings settingsFile
	folders  folderFile
	// conversations are those with agents.
	conversations conversationFile
	// openPage opens another browser's window, at the place a page asks for.
	openPage func(at place)
	phones   *phones // those that may use the console (phone.go)
}

// handler serves the client, and what its pages ask of the app: as it is, to
// the app's own windows, in this process.
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", serveClient(s.client))
	for path, handler := range map[string]http.HandlerFunc{
		"GET /sessions":       s.sessions.serveSessions,
		"GET /file":           s.sessions.serveRead,
		"POST /file":          s.sessions.serveOpen,
		"GET /hosts":          s.sessions.serveHosts,
		"GET /ports":          s.sessions.servePorts,
		"POST /forward":       s.sessions.serveForward,
		"GET /shown":          s.serveShown,
		"GET /build":          serveBuild,
		"POST /raise":         s.serveRaise,
		"POST /vscode":        s.serveVSCode,
		"/settings":           s.settings.serve,
		"POST /settings/open": s.settings.serveOpen,
		"GET /folders":        s.folders.serve,
		"POST /folders":       s.folders.serveUse,

		"GET /conversations":         s.conversations.serve,
		"GET /conversations/find":    s.sessions.serveConversations,
		"GET /folders/find":          s.sessions.serveFoldersIn,
		"POST /conversations":        s.conversations.serveListed,
		"POST /conversations/remove": s.conversations.serveRemove,

		"GET /fonts":         serveFonts,
		"GET /phones":        s.servePhoneList,
		"POST /pair":         s.serveCode,
		"POST /unpair":       s.serveUnpair,
		"GET /themes":        s.serveThemes,
		"GET /themes/{name}": s.serveTheme,
	} {
		mux.Handle(path, handler)
	}
	return mux
}

// portHandler serves a browser's pages, on a port, which others can reach: all
// but the client's files are behind guard. What the app's own windows ask of
// Wails, a browser's ask here.
func (s *server) portHandler() http.Handler {
	asked := http.NewServeMux()
	asked.Handle("/", s.handler())
	asked.HandleFunc("GET /ws", s.serveSocket)
	asked.HandleFunc("POST /new", s.serveNew)
	asked.HandleFunc("POST /open", s.serveOpen)
	asked.HandleFunc("POST /bye", s.serveBye)

	mux := http.NewServeMux()
	mux.Handle("/", guard(s.token, asked))
	for _, path := range []string{"/{$}", "/static/", "/src/", "/vendor/"} {
		mux.Handle("GET "+path, serveClient(s.client))
	}
	return mux
}

// serveSocket serves a page in a browser's WebSocket.
func (s *server) serveSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(64 << 20) // a command may be long: as Wails' streams have it
	s.open.add()
	defer s.open.remove()
	s.serve(socket{conn, r.Context()})
}

// serve relays a session to a page: the one at the place it says
// first. Or if it says to watch, it's told of the sessions there.
func (s *server) serve(p page) {
	defer p.Close()
	msg, err := p.Receive()
	if err != nil {
		return
	}
	var at struct {
		place
		Watch bool // to be told of the host's sessions, instead, as they change
	}
	json.Unmarshal(msg, &at)
	relay, err := s.sessions.relay(at.Host)
	if err != nil {
		sendError(p, err)
		return
	}
	switch {
	case at.Watch:
		relay.watch(p)
	default:
		relay.serve(p, at.place)
	}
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
	s.openPage(parsePlace(body(r)))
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

// A knownHost is somewhere to run sessions, for a page to offer.
type knownHost struct {
	Host string `json:"host"` // as pages name it
	Name string `json:"name"`
	Via  string `json:"via,omitempty"` // what it's reached by, if it isn't only this machine
}

const viaWSL = "WSL"

// serveHosts serves the hosts to run sessions on that are known: this machine (on
// Windows, each WSL distribution and itself), and the hosts ~/.ssh/config names.
func (h *hosts) serveHosts(w http.ResponseWriter, req *http.Request) {
	known := []knownHost{{Host: thisHost, Name: localName(h.config)}}
	if h.config.inWSL() {
		known[0].Via = viaWSL
	}
	for _, name := range h.distros {
		if name != h.config.Distro || h.config.Windows {
			known = append(known, knownHost{Host: inDistro + name, Name: name, Via: viaWSL})
		}
	}
	if h.config.inWSL() {
		known = append(known, knownHost{Host: windowsHost, Name: windowsName})
	}
	home, _ := os.UserHomeDir()
	if f, err := os.Open(filepath.Join(home, ".ssh", "config")); err == nil {
		defer f.Close()
		for _, name := range sshHosts(bufio.NewScanner(f)) {
			known = append(known, knownHost{Host: name, Name: name, Via: "SSH"})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(known)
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
