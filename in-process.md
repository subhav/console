# The app's own windows, with no port

The page of a window of the app's own has always come from the app in-process, but
everything it then asks went to a loopback port, with a token. Wails 3.1 has streams,
which are like a WebSocket but in-process. **Decided: adopted**, on
`claude/prototype`; an agent's connection too, on `claude/acp`.

## Two routes, one of each thing

```
a browser's page ──HTTP, WebSocket──▶ port ─▶ guard ─┬─▶ server.handler   requests
the app's own    ──Wails, in-process ────────────────┴─▶ server.serve     a connection ─▶ relay
```

- **Requests** (`/sessions`, `/file`, ...) have one `http.Handler`. Wails is given it as
  it is; on a port it's behind the guard, which now has all but the client's files.
- **A connection** is anything with these. Wails' `*StreamConn` has them already, so
  only the WebSocket needs an adapter (15 lines), and nothing past it knows which it has:

  ```go
  type page interface {
  	Receive() ([]byte, error)
  	Send([]byte) error
  	Close() error
  }
  ```
- **Where to**: a stream has no URL, so the page says its place in the first message, on
  either.
- **In the page**, one function, `connect()`, makes one or the other. Wails' has a
  WebSocket's interface, so the rest is as it was. It's 9 KB, of Wails' own code.

## What goes, in the app's own windows

The port, the token, the rule for other origins, and the switch that turns off Local
Network Access checks in WebView2. So does a guess the relay made: whether a page had
gone, or its connection was lost, by which windows still showed the session. In-process
there's nothing to lose. On a Mac, other users can't see a token if there's none.

`console web`, and a browser's window where there's no web view, are as they were.

## What it costs

46 more lines, not fewer, without tests. And, in ms, with a WebSocket beside it, medians
of two runs each:

| | Windows, stream | socket | GitHub's Macs, stream | socket | WebKitGTK, stream | socket |
|---|---|---|---|---|---|---|
| A request the session answers at once | 2.3–2.4 | 0.7 | 1–2 | 1 | 3–4 | 0–1 |
| A key, till it's shown | 28–30 | 24–27 | 24–33 | 23–34 | 34–40 | 32 |
| 20,000 lines, asked for | 18–24 | 20–26 | 15–21 | 14–20 | 36–43 | 21–28 |
| A request, as another tab runs `yes` | 4–5 | 1 | 2–3 | 1 | (drawn in software: too slow to say) | |

Each message of the page's is a request, and all a window's connections share one that
waits for answers: a few milliseconds.

`tools/streams/time.sh`, on `claude/wails-streams`, is what times both; from WSL, on
Windows. Close every other console first: WebView2 seems to refuse a window whose
options differ from those of one that's open, and two builds' may.
