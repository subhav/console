Windows, launchers and servers
==============================

Status: in use, but in between. This is how the console's window reaches
its shell today, what's transitional about that, where it's heading, and
what to clean up on the way.

The pieces
----------

- The **server** (`console -serve`, `cmd/console/server`) runs shells in
  ptys and serves sessions over a WebSocket, one session per connection.
  It also serves the web client (`web/`, embedded), for browsers.
- The **launcher** (`console -app`, `console.exe`, `cmd/console/launch`)
  runs a server as its child, here, in WSL or over ssh, and opens a window
  onto it. It exits with the server, and the server exits when the
  launcher's pipe to it (its stdin) closes.
- The **window** is either a browser's app window (`--app`), whose page
  comes from the server, or on Windows a WebView2 of the launcher's own,
  through Wails, whose page is the client built into `console.exe`.

The server's first line on stdout is a handshake: the launcher protocol's
version, where it listens and its token. Later lines report a browser
window's place.

How a window reaches its shell
------------------------------

| Launch | Window | Page from | Connects to | Behind that |
|---|---|---|---|---|
| `console` (plain) | any browser | server | server's port | the server |
| `console -app` | browser `--app` | server | server's port | the server |
| `-app -ssh host` | browser `--app` | server, through the tunnel | `ssh -L` port | Unix socket in the remote `/tmp`, the server |
| `console.exe` (WSL) | WebView2 | `console.exe` (`wails.localhost`) | server's port, by WSL's port forwarding | the server in WSL |
| `console.exe -ssh host` | WebView2 | `console.exe` | `ssh -L` port | Unix socket in the remote `/tmp`, the server |

So a window always reaches the server over a port on 127.0.0.1, behind the
token. Copying the server: a launcher runs a `console-<os>-<arch>` beside
it (or itself) on a host it can't otherwise trust to be the same version,
copying it over ssh into `~/.cache/raggedy-console/<hash>/`.

Constraints found on the way
----------------------------

How sure each is: seen means it happened in a test or on Windows; read
means it's from the code or the documentation, untried.

- WebView2 serves a page in-process (Wails' `wails.localhost`) only by
  answering requests one at a time. A WebSocket needs a connection that
  stays open, so the page's WebSocket has to reach a real socket. (Seen,
  with a test program (`tools/webview2-test`, in 45b4841) in Edge 159's WebView2: a WebSocket to
  `ws://wails.localhost/ws` fails at once, and the app's handler never
  sees it.)
- Chromium's Local Network Access checks block a page from its own origin
  (`wails.localhost`) reaching 127.0.0.1 in Playwright's Chromium, with the
  page served by request interception as Wails serves it. WebView2 doesn't,
  so far: with them on, Edge 159's let the page `fetch` from and open a
  WebSocket to 127.0.0.1 (seen, with the same program). The window
  turns them off anyway, in case a later WebView2 enforces them; the
  browser tests must.
- WebView2 ignores a page's `window.close()` unless the app handles it,
  and Wails doesn't. (Seen: an older page's close left the window open
  until its server exited.) The window's page asks the launcher instead,
  by message.
- Wails' Linux and macOS code sets up GTK or AppKit when a program that
  links it starts. The server and the pager are the same binary, so Wails
  can't be in a Linux or macOS server build: a native window there means a
  separate binary. (Read, in Wails v3.1.0's `init` functions.)
- Defender's machine-learning model flags the unsigned `console.exe`
  (Trojan:Win32/Bearfoos.A!ml). Code signing is the fix; reporting false
  positives works per build.

Where it's heading
------------------

**A session over stdio.** `console -serve -stdio`: one session on the
server's stdin and stdout, its JSON messages one per line, with no HTTP,
WebSocket, port or token. The launcher already has those pipes, through
ssh or `wsl.exe`. That removes `ssh -L`, the remote socket and its
cleanup, and the reliance on WSL's port forwarding. It's one stream for one
session: no multiplexer until something needs several.

**The launcher relays.** The page's side of that stream is one of:

- A WebSocket to a loopback port the launcher listens on: the page sees
  the same thing as in local `--app` mode, only the launcher, not the
  server, is behind the port. It ends the WebSocket and passes messages
  on, so a page that reconnects (after sleep, a reload) can be put back
  on the same session: the shell survives.
- WebView2's message channel: no port at all, and with it no token, origin
  rule or Local Network Access exception. But the client needs a second
  kind of connection, and each output chunk crosses the JavaScript bridge
  as a string: measure that first.

Browser windows keep working: for a local launch the server's own port
already has this shape, and for `-ssh` the launcher would serve the page
and the relay on its loopback port.

**The window first.** With the page in `console.exe`, the window can open
before the server is up and show connecting, errors (in place of the
separate error page), and later ssh's password prompt.

Later, maybe
------------

- A tmux-style server: sessions that outlive windows, several to a server.
  The session protocol stays as it is; a layer around it (a session ID per
  message, or a multiplexer such as yamux, whose session is a
  `net.Listener`) picks the session.
- Native windows on Linux and macOS: Wails in a separate window binary, or
  WebKitGTK and WKWebView loaded at run time through purego. Wails v3 has
  experimental purego backends for both.
- A single-file `console.exe` with the Linux build embedded: needs the
  Linux build first, so a build program, not `go generate` (which `go
  build` never runs, and a binary that can't be committed would leave a
  fresh checkout unbuildable).
- A build program (`go run ./cmd/console/build-windows`) for the two
  Windows-side binaries, so they're never out of step.
- Version information and a manifest in `console.exe`'s resources; code
  signing.

Cleanup
-------

What's in between now, to factor as the above lands:

1. **Two ways to keep a window's place.** A browser window reports its
   bounds through the page, the server (`Request.Window`, `WindowReport`)
   and the launcher, and is put back by the page itself (`#window=`,
   `resizeTo`). The WebView2 window saves its own as it closes. The units may
   differ too (CSS pixels from the page, Wails' own from the window), in
   one `window.json`. With the stdio session, the server needn't be involved.
2. **Two lifecycles.** A browser window's server exits by idle timers and
   the `/bye` beacon, since it can't tell a closed window from a reload.
   The WebView2 window's launcher knows, and stops the server itself. The
   timers and beacon stay for browsers only; the WebView2 page still
   sends its beacon, harmlessly.
3. **The page's window.** `web/src/main.js` asks either the browser
   (`window.close()`, `document.title`, `resizeTo`) or the launcher
   (`postMessage`: `close`, `title:`, `open:`) through scattered checks.
   One small module with the two implementations would do.
4. **The server knows about launchers.** `Config.Launched`, the stdout
   reports, the `window` request and the `wails.localhost` origin are all
   there for the launcher's sake. Most of it goes with the stdio session.
5. **`launch.go` does a lot.** Server commands for ssh, WSL and here,
   copying the binary, the handshake, the window's lifecycle, logging and
   the error page. Split by what varies: ssh, WSL, the window.
6. **Versions.** The launcher protocol has one; the session protocol
   (`server/protocol.go`) doesn't. The client in `console.exe` and a
   server elsewhere can now differ, so `hello` should carry one.
7. **Logging.** Only `console.exe` without a terminal logs to a file
   (`launcher.log`); the server's lines go through it unchanged.
8. **Untested pieces.** The WebView2 window runs only on Windows, by hand;
   macOS doesn't build (`internal/pager`'s `TCGETS`).
