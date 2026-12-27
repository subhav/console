# Where to ask the host for a file

A console needs two kinds of answer: a session's (run this, more lines) and its
host's (open this file, read that one). Two designs are built, and pass the same
tests. **A** is on `claude/prototype` and `claude/acp`. **B** is on
`claude/host-stream`, for shells and agents.

## A: the connection answers both

```
page ══ one WebSocket ══ app ══ one stream ══ relay ══ socket ══ session
        session's and host's messages           │
        together                                └─ answers "open" and "read"
```

- A connection is to a host, and to one thing there: a session, or an agent.
- The relay reads each request's type. It answers what's the host's, and passes on
  the rest. Its answers go between the session's lines, so it has to keep lines whole.
- A file is a message like any other: JSON, a picture in base64, with a number to
  match it to its request.
- An agent's stream is ACP with our messages among it, told apart by `type`.
- Any client can ask, even one with no mux, as VS Code's is.

## B: files have streams of their own

```
page ══ WebSocket ═════ app ══ stream ══ relay ══ socket ══ session
     ── GET /file ─────     ── stream ── mux: reads the file
     ── POST /file ────     ── stream ── mux: opens it
```

- A connection starts with one message about the host: its home folder, and what
  opens files there. After that the relay copies bytes, and knows nothing of them.
- A file is a web request to the app, which opens a stream for it, as it does for
  ports and the list of sessions. Its bytes are sent as they are.
- An agent's stream is ACP alone, after that message and the one with its folder.
- Only the app can ask. VS Code has no mux, and doesn't need one for this: it opens
  files itself, and gets the first message as before.

## What was measured

On this machine, with a pretend ssh that passes 2 MB/s, 50 ms late, and a 3.9 MB
picture. Middle of five; the five were within 10% of each other.

| | A | B |
| --- | --- | --- |
| `echo`, with nothing else going on | 0.11 s | 0.11 s |
| `echo`, while the picture comes | 3.6 s | 0.17 s |
| Till the picture shows | 3.7 s | 3.3 s |
| Reading a file, behind 8 viewers that don't return | 0.4 s | 5.2 s |
| Code, without tests | | 121 lines fewer |

- **While a file comes, A's shell stands still.** Its output waits behind the file.
  Over a fast link, or for a small file, nobody would notice.
- **B can run out of requests.** A browser makes six at a time to one server. A
  viewer that doesn't return till it's closed holds one, for up to 5 seconds,
  after which we take it that it opened. It takes six within 5 seconds to notice.
  A shorter wait would do, but a failure after it isn't told.
- With the connection lost, both say so.

## What each makes easier

| | A | B |
| --- | --- | --- |
| One more thing to ask the host | A message, in the protocol of every connection | A stream, and a path of the app's |
| Something for VS Code to ask, too | Works | Needs a mux there, or a way of its own |
| A command that shows a file | it asks through the session, as `$BROWSER` does, and the page then reads the file | The same |
| Bigger files, or folders to browse | Hold up the shell more | Don't |
| Another way to serve a session | It must answer the host's requests as well | It only copies |

A strict version of B would also ask for that first message on a stream of its
own. It wasn't built: the message has to be there before the first prompt, for `~`
in its folder, and at the front of the stream it always is.

## Recommendation

B. It keeps sessions and agents as streams that nothing has to understand, it's
less code, and the shell doesn't wait. What it gives up is asking from a
connection with no mux, which nothing does today.

To take it, the experiment's commits go on `claude/prototype`, and `claude/acp` is
rebased. To leave it, nothing changes, and the branch can be deleted.

Not tried: Windows, a Mac, or a real ssh connection.
