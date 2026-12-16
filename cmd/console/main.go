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

	"github.com/raggedy/console/web"
)

var (
	addr   = flag.String("addr", "127.0.0.1:14501", "Address to listen on")
	webDir = flag.String("web_dir", "", "Serve the client from this directory instead of the embedded copy (for development)")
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

// serveSession speaks the JSON protocol on one connection.
//
// STUB: there is no shell behind this yet. The next step is to move
// web_shell's bash command server in here (pty for stdout, pipe for stderr,
// the tcsetpgrp hook for the foreground process group) and stream real output.
func serveSession(ctx context.Context, conn *websocket.Conn) {
	dir, _ := os.Getwd()
	send := func(u Update) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return wsjson.Write(ctx, conn, u)
	}
	if err := send(Update{Type: "hello", Shell: "stub", Dir: dir}); err != nil {
		return
	}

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
			code := 0
			send(Update{Type: "started", ID: req.ID})
			send(Update{Type: "output", ID: req.ID, Stream: "stdout",
				Data: "no shell attached yet; received " + strconv.Quote(req.Command) + "\n"})
			if strings.Contains(req.Command, "fail") {
				send(Update{Type: "output", ID: req.ID, Stream: "stderr", Data: "stub: asked to fail\n"})
				code = 1
			}
			send(Update{Type: "exit", ID: req.ID, Code: &code, Dir: dir})
		case "cancel":
			// Nothing runs long enough to cancel yet.
		default:
			send(Update{Type: "error", ID: req.ID, Message: "unknown request type " + strconv.Quote(req.Type)})
		}
	}
}
