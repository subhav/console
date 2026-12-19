package session

import "github.com/raggedy/console/internal/shell"

// Messages exchanged in a session, between the client and the server, as
// JSON: a line each over the server's stdio, and a message each over the
// app's WebSocket. Keep in sync with web/src/protocol.d.ts, which says what each
// means.

// Version is the session protocol's, which hello says: a launcher may relay
// to a server of another version, and a client and server of different
// versions may not understand each other. Change it when they wouldn't.
const Version = 2

// Request is a client → server message. Type selects which fields are used.
type Request struct {
	Type    string `json:"type"`          // "run" | "input" | "interrupt" | "stop" | "resize" | "history" | "complete" | "suggest" | "pager" | "dir" | "eof" | "open" | "window" | "colors" | "output"
	ID      int    `json:"id,omitempty"`  // the command; complete, history: whose program answers, if any
	Req     int    `json:"req,omitempty"` // complete, suggest, output: echoed by the answer
	Command string `json:"command,omitempty"`
	Data    string `json:"data,omitempty"`
	Cols    uint16 `json:"cols,omitempty"`
	Rows    uint16 `json:"rows,omitempty"`
	Action  string `json:"action,omitempty"` // pager: "more" | "search" | "close"; dir: "prev" | "next"
	Lines   int    `json:"lines,omitempty"`
	Query   string `json:"query,omitempty"`
	URI     string `json:"uri,omitempty"`  // open: a file:// link from output, #line:col for a location
	Fg      string `json:"fg,omitempty"`   // colors: the client's text color, #rrggbb
	Bg      string `json:"bg,omitempty"`   // colors: its background
	From    int    `json:"from,omitempty"` // output: the byte to start at
}

// Update is a server → client message. Type selects which fields are used.
type Update struct {
	Type       string `json:"type"` // "hello" | "output" | "exit" | "mode" | "screen" | "job" | "history" | "completions" | "suggestion" | "pager" | "dir" | "keys" | "browse" | "kept" | "closed" | "error"
	ID         *int   `json:"id,omitempty"`
	Req        *int   `json:"req,omitempty"`     // completions, suggestion, kept: the request answered
	Version    int    `json:"version,omitempty"` // hello
	Shell      string `json:"shell,omitempty"`
	Dir        string `json:"dir,omitempty"`
	Stream     string `json:"stream,omitempty"` // "stdout" | "stderr" | "pager" | "stdin"
	Data       string `json:"data,omitempty"`
	Code       *int   `json:"code,omitempty"`
	Echo       *bool  `json:"echo,omitempty"`
	Canonical  *bool  `json:"canonical,omitempty"`
	LineEditor *bool  `json:"lineEditor,omitempty"` // mode: it reads lines in a line editor we drive
	Alternate  *bool  `json:"alternate,omitempty"`
	// keys: how the program wants keys and pastes sent
	AppCursor      *bool              `json:"appCursor,omitempty"`
	BracketedPaste *bool              `json:"bracketedPaste,omitempty"`
	Pgid           *int               `json:"pgid,omitempty"`
	Name           string             `json:"name,omitempty"`
	Entries        []string           `json:"entries,omitempty"`
	Word           string             `json:"word,omitempty"`
	Items          []shell.Completion `json:"items,omitempty"`
	State          string             `json:"state,omitempty"`
	Lines          *int               `json:"lines,omitempty"`
	Message        string             `json:"message,omitempty"`
	URL            string             `json:"url,omitempty"`    // browse: a web page to open, in the user's browser
	Output         []Part             `json:"output,omitempty"` // kept
	End            *int               `json:"end,omitempty"`    // kept: the byte the output ends at
}

func ptr[T any](v T) *T { return &v }
