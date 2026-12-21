package session

import (
	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/shell"
)

// Messages exchanged in a session, between the client and the server, as
// JSON: a line each over the server's stdio, and a message each over the
// app's WebSocket. Keep in sync with web/src/protocol.d.ts, which says what each
// means.

// Version is the session protocol's, which hello says: a launcher may relay
// to a server of another version, and a client and server of different
// versions may not understand each other. Change it when they wouldn't.
const Version = 3

// Request is a client → server message. Type selects which fields are used.
// The server's own (see package server) are of the same form: "attach",
// "info" and "kill" open a connection to a session's socket; "bye", from
// the app, says the client is going on purpose.
type Request struct {
	Type    string `json:"type"`          // "run" | "input" | "interrupt" | "stop" | "resize" | "history" | "complete" | "suggest" | "pager" | "dir" | "eof" | "open" | "read" | "colors" | "lines" | "find"
	ID      int    `json:"id,omitempty"`  // the command; complete, history: whose program answers, if any
	Req     int    `json:"req,omitempty"` // complete, suggest, lines, find, read: echoed by the answer
	Command string `json:"command,omitempty"`
	Data    string `json:"data,omitempty"`
	Cols    uint16 `json:"cols,omitempty"`
	Rows    uint16 `json:"rows,omitempty"`
	Action  string `json:"action,omitempty"` // pager: "more" | "search" | "close"; dir: "prev" | "next"
	Lines   int    `json:"lines,omitempty"`
	Query   string `json:"query,omitempty"`
	URI     string `json:"uri,omitempty"`  // open, read: a file:// link from output, #line:col for a location
	Fg      string `json:"fg,omitempty"`   // colors: the client's text color, #rrggbb
	Bg      string `json:"bg,omitempty"`   // colors: its background
	Cell    int    `json:"cell,omitempty"` // lines: of the command's output
	From    int    `json:"from,omitempty"` // lines: the first line
	To      int    `json:"to,omitempty"`   // lines: after the last
}

// Update is a server → client message. Type selects which fields are used.
type Update struct {
	Type    string `json:"type"` // "hello" | "output" | "exit" | "mode" | "screen" | "job" | "history" | "completions" | "suggestion" | "pager" | "dir" | "keys" | "browse" | "cell" | "lines" | "live" | "dropped" | "range" | "found" | "file" | "status" | "command" | "closed" | "error"
	ID      *int   `json:"id,omitempty"`
	Req     *int   `json:"req,omitempty"`     // completions, suggestion, range, found, file: the request answered
	Version int    `json:"version,omitempty"` // hello
	Session string `json:"session,omitempty"` // hello: the session's, to attach to again
	// hello: sent to a client that attached, with the session as it is
	// after it, each command remembered sent as "command"
	Attached bool   `json:"attached,omitempty"`
	Command  string `json:"command,omitempty"` // command: what was run
	Started  int64  `json:"started,omitempty"` // command: when, in ms since the epoch
	Ended    int64  `json:"ended,omitempty"`   // command: when it ended, with code, if it has
	Shell    string `json:"shell,omitempty"`
	Dir      string `json:"dir,omitempty"`
	Home     string `json:"home,omitempty"`    // hello: the user's home folder
	Host     string `json:"host,omitempty"`    // hello: this machine's name, if the user is at another
	Desktop  bool   `json:"desktop,omitempty"` // hello: files open where the user sees them
	Stream   string `json:"stream,omitempty"`  // "stdout" | "stderr" | "pager" | "stdin"
	Data     string `json:"data,omitempty"`    // output: for the full screen; file: its text
	// cell, lines, live: of a command's output (see output.go)
	Cell        *int         `json:"cell,omitempty"`
	Page        bool         `json:"page,omitempty"`        // cell: it starts a page
	Interactive bool         `json:"interactive,omitempty"` // cell: a terminal's, typing and all
	Lead        lines.Line   `json:"lead,omitempty"`        // cell: the prompt its input follows
	From        *int         `json:"from,omitempty"`        // lines: the first's number; dropped: how many are gone
	Content     []lines.Line `json:"content,omitempty"`     // lines, live, range
	Cursor      *[2]int      `json:"cursor,omitempty"`      // live: row, column
	Found       []Found      `json:"found,omitempty"`
	Code        *int         `json:"code,omitempty"`
	Echo        *bool        `json:"echo,omitempty"`
	Canonical   *bool        `json:"canonical,omitempty"`
	LineEditor  *bool        `json:"lineEditor,omitempty"` // mode: it reads lines in a line editor we drive
	Alternate   *bool        `json:"alternate,omitempty"`
	// keys: how the program wants keys and pastes sent
	AppCursor      *bool              `json:"appCursor,omitempty"`
	BracketedPaste *bool              `json:"bracketedPaste,omitempty"`
	Pgid           *int               `json:"pgid,omitempty"`
	Name           string             `json:"name,omitempty"`
	Entries        []string           `json:"entries,omitempty"`
	Status         []Shown            `json:"status,omitempty"` // status: all there are (none, if left out)
	Root           string             `json:"root,omitempty"`   // status: the top folder of the repo the shell's in
	Word           string             `json:"word,omitempty"`
	Items          []shell.Completion `json:"items,omitempty"`
	State          string             `json:"state,omitempty"`
	Lines          *int               `json:"lines,omitempty"`
	Message        string             `json:"message,omitempty"`
	URL            string             `json:"url,omitempty"` // browse: a web page to open, in the user's browser
}

func ptr[T any](v T) *T { return &v }
