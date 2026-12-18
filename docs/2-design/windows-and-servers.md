Windows, launchers and servers
==============================

Status: in use. How the console's window reaches its shell, what that
rests on, and what's left.

The pieces
----------

The core is a shell session on Linux (or macOS), and the rest sits around
it in layers, each of which could go without the ones inside it noticing.

- The **session** (`console -stdio`, `cmd/console/server`) runs a shell in
  a pty, and speaks the session protocol (`server/protocol.go`,
  `web/src/protocol.d.ts`) on its stdin and stdout, a JSON message per
  line. It exits with its shell, or when its stdin closes. It knows
  nothing of HTTP, windows or launchers. `hello` says the protocol's
  version.
- The **relay** (`cmd/console/relay`) serves the web client on a loopback
  port, behind a per-launch token, and relays each WebSocket a page opens
  to a session it runs as a child, by whatever command it's given. It
  checks that the session speaks the client's version. Plain `console` is
  the relay with a command that runs `console -stdio` here.
- The **launcher** (`console -app`, `console.exe`, `cmd/console/launch`)
  is a relay whose sessions run here, in WSL (`wsl.exe`) or over ssh, and
  which opens a window onto itself and exits with it. It finds or copies
  the console on an ssh host. It starts the first session before the
  window opens, so a failure is reported before there's a window.
- The **window** is a browser's tab (plain `console`); a browser's app
  window (`--app`), whose page comes from the launcher; or on Windows a
  WebView2 of the launcher's own, through Wails, whose page is the client
  built into `console.exe`. `web/src/window.js` has what differs between
  them.

How a window reaches its shell
------------------------------

| Launch | Window | Page from | Connects to | Session through |
|---|---|---|---|---|
| `console` (plain) | any browser | the relay | the relay's port | a child, here |
| `console -app` | browser `--app` | the launcher | the launcher's port | a child, here |
| `-app -ssh host` | browser `--app` | the launcher | the launcher's port | `ssh host console -stdio` |
| `console.exe` (WSL) | WebView2 | `console.exe` (`wails.localhost`) | the launcher's port | `wsl.exe ... console -stdio` |
| `console.exe -ssh host` | WebView2 | `console.exe` | the launcher's port | `ssh host console -stdio` |

Each connection is a session of its own: a reload, or a reconnect after the
computer sleeps, starts a new shell. A browser's app window keeps its
place by telling the launcher (`POST /window`), and says goodbye as it goes
(`POST /bye`), so the launcher can tell a closed window from a reload or a
lost connection; it exits once none is open. The WebView2 window keeps its
own place as it closes, and the launcher exits with it.

Copying the console: a launcher runs a `console-<os>-<arch>` beside it (or
itself) on a host it can't otherwise trust to be the same version, copying
it over ssh into `~/.cache/raggedy-console/<hash>/`.

Constraints found on the way
----------------------------

How sure each is: seen means it happened in a test or on Windows; read
means it's from the code or the documentation, untried.

- WebView2 serves a page in-process (Wails' `wails.localhost`) only by
  answering requests one at a time. A WebSocket needs a connection that
  stays open, so the page's WebSocket has to reach a real socket. Seen in
  Edge 159's WebView2, with a test program (`tools/webview2-test`, in
  45b4841): a WebSocket to `ws://wails.localhost/ws` fails at once, and the
  app's handler never sees it.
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

Later, maybe
------------

- Sessions that outlive connections: the relay keeps a session when its
  page goes, for a reload or a reconnect after sleep to take back, so the
  shell survives.
- A tmux-style server: sessions that outlive windows, several to a server.
  The session protocol stays as it is; a layer around it (a session ID per
  message, or a multiplexer such as yamux, whose session is a
  `net.Listener`) picks the session.
- The window first: with the page in `console.exe`, the window can open
  before the session starts and show connecting, errors (in place of the
  separate error page), and ssh's password prompt.
- WebView2's message channel in place of the launcher's loopback port: no
  port, token, origin rule or Local Network Access exception. But the
  client needs a second kind of connection, and each output chunk crosses
  the JavaScript bridge as a string: measure that first.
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

What's left
-----------

- **Two ways to keep a window's place.** A browser window reports its
  bounds, in CSS pixels, and is put back by the page itself (`#window=`,
  `resizeTo`); the WebView2 window saves its own, in Wails' units, as it
  closes. Both go in one `window.json`.
- **Logging.** Only `console.exe` without a terminal logs to a file
  (`launcher.log`); sessions' lines go through it unchanged.
- **Untested pieces.** The WebView2 window runs only on Windows, by hand;
  macOS doesn't build (`internal/pager`'s `TCGETS`).
