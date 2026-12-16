// Command console serves the Raggedy Console web client and its session
// WebSocket.
//
// Run from the repository root. During development, serve the client straight
// from disk so that editing a file and refreshing the browser is the whole loop:
//
//	go run ./cmd/console -web_dir=web
//
// Without -web_dir, the client embedded in the binary is served.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/raggedy/console/internal/bash"
	"github.com/raggedy/console/web"
)

var (
	addr     = flag.String("addr", "127.0.0.1:14501", "Address to listen on")
	webDir   = flag.String("web_dir", "", "Serve the client from this directory instead of the embedded copy (for development)")
	startDir = flag.String("dir", os.Getenv("HOME"), "Directory to start shells in")
)

func main() {
	flag.Parse()
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	var client fs.FS
	if *webDir != "" {
		client = os.DirFS(*webDir)
	} else {
		client = web.FS
	}

	token := newToken()
	mux := http.NewServeMux()
	mux.Handle("/", noCache(http.FileServerFS(client)))
	mux.Handle("/ws", requireLocalHost(sessionHandler(token)))

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Open http://%s/#token=%s", ln.Addr(), token)
	log.Fatal(http.Serve(ln, mux))
}

// newToken returns a random per-launch secret. Any web page can send requests
// to localhost, so the WebSocket requires this token in addition to the
// Origin check that websocket.Accept does by default.
func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// requireLocalHost rejects requests whose Host header isn't a loopback name,
// which defeats DNS rebinding (where Origin and Host both name the attacker).
func requireLocalHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		switch strings.Trim(host, "[]") {
		case "localhost", "127.0.0.1", "::1":
			next.ServeHTTP(w, r)
		default:
			http.Error(w, "forbidden host", http.StatusForbidden)
		}
	})
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func sessionHandler(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.URL.Query().Get("token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, nil) // nil options: same-origin only
		if err != nil {
			log.Println(err)
			return
		}
		defer conn.CloseNow()
		serveSession(r.Context(), conn)
	})
}

// serveSession runs one bash session for the life of a connection.
//
// TODO: sessions should outlive connections, so that reloading the page or
// opening a second window reattaches instead of starting a new shell.
func serveSession(ctx context.Context, conn *websocket.Conn) {
	sess, err := bash.Start(bash.Options{Dir: *startDir})
	if err != nil {
		log.Println("starting bash:", err)
		conn.Close(websocket.StatusInternalError, "could not start bash")
		return
	}
	defer sess.Close()

	send := func(u Update) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return wsjson.Write(ctx, conn, u)
	}

	// Forward session events. Keep draining after errors so the session
	// can always deliver its final Closed event.
	go func() {
		ok := true
		for e := range sess.Events() {
			if ok {
				ok = send(toUpdate(e)) == nil
			}
			if e.Kind == bash.Closed {
				conn.Close(websocket.StatusNormalClosure, "shell exited")
				return
			}
		}
	}()

	for {
		var req Request
		if err := wsjson.Read(ctx, conn, &req); err != nil {
			var syntaxErr *json.SyntaxError
			if errors.As(err, &syntaxErr) {
				send(Update{Type: "error", Message: "malformed request"})
				continue
			}
			return
		}
		switch req.Type {
		case "run":
			if err := sess.Run(req.ID, req.Command); err != nil {
				send(Update{Type: "error", ID: ptr(req.ID), Message: err.Error()})
			}
		case "input":
			if err := sess.Input(req.Data); err != nil {
				send(Update{Type: "error", Message: err.Error()})
			}
		case "interrupt":
			sess.Interrupt()
		case "stop":
			sess.Stop()
		case "resize":
			if err := sess.Resize(req.Cols, req.Rows); err != nil {
				send(Update{Type: "error", Message: err.Error()})
			}
		default:
			send(Update{Type: "error", Message: "unknown request type " + strconv.Quote(req.Type)})
		}
	}
}

func toUpdate(e bash.Event) Update {
	switch e.Kind {
	case bash.Ready:
		return Update{Type: "hello", Shell: "bash", Dir: e.Dir}
	case bash.Output:
		return Update{Type: "output", ID: ptr(e.ID), Stream: e.Stream, Data: e.Data}
	case bash.Exit:
		return Update{Type: "exit", ID: ptr(e.ID), Code: ptr(e.Code), Dir: e.Dir}
	case bash.Mode:
		return Update{Type: "mode", Echo: ptr(e.Echo), Canonical: ptr(e.Canonical)}
	case bash.Screen:
		return Update{Type: "screen", ID: ptr(e.ID), Alternate: ptr(e.Alternate)}
	case bash.Job:
		return Update{Type: "job", ID: ptr(e.ID), Pgid: ptr(e.Pgid), Name: e.Name}
	case bash.Closed:
		return Update{Type: "closed", Code: ptr(e.Code)}
	}
	return Update{Type: "error", Message: fmt.Sprintf("unknown event %d", e.Kind)}
}
