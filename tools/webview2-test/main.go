//go:build windows

// Command webview2-test checks two things about WebView2 under Wails that
// docs/2-design/windows-and-servers.md relies on, and writes what it found
// to webview2-test.txt beside itself, then opens that. Build it on any
// machine, run it on Windows:
//
//		GOOS=windows go build -ldflags=-H=windowsgui -o webview2-test.exe ./tools/webview2-test
//
//	 1. Whether a page served in-process (http://wails.localhost) can open a
//	    WebSocket to its own origin, and whether the app's request handler
//	    sees the attempt.
//	 2. Whether that page can reach a server on 127.0.0.1 (fetch and
//	    WebSocket) with Chromium's Local Network Access checks on (the first
//	    run) and off (the second).
package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	mu  sync.Mutex
	out *os.File
)

func note(format string, args ...any) {
	mu.Lock()
	defer mu.Unlock()
	fmt.Fprintf(out, time.Now().Format("15:04:05.000 ")+format+"\n", args...)
}

const page = `<!DOCTYPE html><meta charset="utf-8"><title>WebView2 test</title>
<body style="font: 14px Consolas, monospace"><script>
const port = new URLSearchParams(location.search).get("port");
const say = (m) => { chrome.webview.postMessage(m); document.body.append(m, document.createElement("br")); };
function ws(url) {
  return new Promise((res) => {
    let s;
    try { s = new WebSocket(url); } catch (e) { return res("threw: " + e); }
    const t = setTimeout(() => res("timed out after 8s (did a permission prompt show?)"), 8000);
    s.onmessage = (e) => { clearTimeout(t); res("OPEN, received " + e.data); };
    s.onerror = () => { clearTimeout(t); res("error"); };
    s.onclose = (e) => { clearTimeout(t); res("closed, code " + e.code); };
  });
}
async function get(url) {
  try {
    const r = await Promise.race([fetch(url), new Promise((_, no) => setTimeout(() => no(new Error("timed out after 8s (did a permission prompt show?)")), 8000))]);
    return "OK " + r.status + " " + await r.text();
  } catch (e) { return "failed: " + e.message; }
}
(async () => {
  say("user agent: " + navigator.userAgent);
  say("page origin: " + location.origin);
  say("1. WebSocket to ws://wails.localhost/ws: " + await ws("ws://wails.localhost/ws"));
  say("2a. fetch http://127.0.0.1:" + port + "/ping: " + await get("http://127.0.0.1:" + port + "/ping"));
  say("2b. WebSocket to ws://127.0.0.1:" + port + "/ws: " + await ws("ws://127.0.0.1:" + port + "/ws"));
  say("done");
})();
</script>`

func main() {
	off := len(os.Args) > 1 && os.Args[1] == "-off"
	exe, _ := os.Executable()
	path := filepath.Join(filepath.Dir(exe), "webview2-test.txt")
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if !off {
		flags |= os.O_TRUNC
	}
	var err error
	if out, err = os.OpenFile(path, flags, 0o644); err != nil {
		return
	}
	state := "ON (WebView2's default)"
	if off {
		state = "OFF (--disable-features=LocalNetworkAccessChecks)"
	}
	note("=== Local Network Access checks %s", state)

	// A server on 127.0.0.1, as the console's is.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		note("listen: %v", err)
		return
	}
	port := ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		note("127.0.0.1 server: %s %s from origin %q", r.Method, r.URL.Path, r.Header.Get("Origin"))
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write([]byte("pong"))
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		note("127.0.0.1 server: WebSocket from origin %q", r.Header.Get("Origin"))
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		c.Write(r.Context(), websocket.MessageText, []byte("hello"))
		c.Close(websocket.StatusNormalClosure, "")
	})
	go http.Serve(ln, mux)

	// The app's in-process server for wails.localhost.
	assets := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		note("wails.localhost handler: %s %s (Upgrade: %q, Connection: %q)", r.Method, r.URL.Path, r.Header.Get("Upgrade"), r.Header.Get("Connection"))
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(page))
			return
		}
		http.NotFound(w, r)
	})

	data, _ := os.MkdirTemp("", "webview2-test-")
	defer os.RemoveAll(data)
	wopts := application.WindowsOptions{WebviewUserDataPath: data}
	if off {
		wopts.DisabledFeatures = []string{"LocalNetworkAccessChecks"}
	}
	var app *application.App
	app = application.New(application.Options{
		Name:                        "WebView2 test",
		DisableDefaultSignalHandler: true,
		LogLevel:                    slog.LevelWarn,
		Assets:                      application.AssetOptions{Handler: assets},
		Windows:                     wopts,
		RawMessageHandler: func(_ application.Window, msg string, _ *application.OriginInfo) {
			note("page: %s", msg)
			if msg == "done" {
				go func() { time.Sleep(1500 * time.Millisecond); app.Quit() }()
			}
		},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "WebView2 test (checks " + strings.Fields(state)[0] + ")", URL: fmt.Sprintf("/?port=%d", port), Width: 900, Height: 400,
	})
	go func() { time.Sleep(60 * time.Second); note("gave up after 60s"); app.Quit() }()
	if err := app.Run(); err != nil {
		note("run: %v", err)
	}
	out.Close()

	if !off {
		exec.Command(exe, "-off").Run()
		exec.Command("notepad.exe", path).Start()
	}
}
