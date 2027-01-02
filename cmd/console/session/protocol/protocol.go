// Package protocol is what's said in a session, between a client and the
// server: JSON objects, each with its type, a line each over the server's
// stdio, and a message each over the app's WebSocket. Keep in sync with
// web/src/console/protocol.d.ts, which says what each means. (Detach is only there: it
// ends a connection, so console server takes it, not the session.) Open, Read
// and what answers them, and Host, are the host's, which console server says
// and answers on any connection (package host), not the session.
//
// Each message is a struct of its own, of the Request or Update union,
// named as in protocol.d.ts, its type on the wire said by its type method;
// Encode and DecodeRequest add and read that.
package protocol

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/shell"
)

// Version is the session protocol's, which hello says: an app may relay
// to a server of another version, and a client and server of different
// versions may not understand each other. Change it when they wouldn't.
const Version = 3

// Request is a client → server message.
type Request interface{ requestType() string }

// Update is a server → client message.
type Update interface{ updateType() string }

// Asks is in a request answered by an update with the same Req.
type Asks struct {
	Req int `json:"req"`
}

// Answers is in an update that answers a request (see Asks).
type Answers struct {
	Req int `json:"req"`
}

// CellOf names a cell of a command's output.
type CellOf struct {
	ID   int `json:"id"`
	Cell int `json:"cell"`
}

// Requests.

type (
	Run struct {
		ID      int    `json:"id"`
		Command string `json:"command"`
	}
	Input struct {
		ID   int    `json:"id"`
		Data string `json:"data"`
	}
	Interrupt struct {
		ID int `json:"id"`
	}
	// Suspend is ^Z: the command ends, leaving the shell its job.
	Suspend struct {
		ID int `json:"id"`
	}
	Stop struct {
		ID int `json:"id"`
	}
	Resize struct {
		Cols uint16 `json:"cols"`
		Rows uint16 `json:"rows"`
	}
	// AskHistory asks for the shell's history, or with ID, the history of
	// the program that command runs.
	AskHistory struct {
		ID int `json:"id,omitempty"`
	}
	// Complete asks for completions of Command, the text before the
	// cursor: the shell's, or with ID, the running program's.
	Complete struct {
		Asks
		Command string `json:"command"`
		ID      int    `json:"id,omitempty"`
	}
	Suggest struct {
		Asks
		Command string `json:"command"`
	}
	PagerAction struct {
		ID     int    `json:"id"`
		Action string `json:"action"` // "more" | "search" | "close"
		Lines  int    `json:"lines,omitempty"`
		Query  string `json:"query,omitempty"`
	}
	// Move moves the shell back or forward through its folders, or to one.
	Move struct {
		Action string `json:"action"`        // "prev" | "next" | "to"
		Dir    string `json:"dir,omitempty"` // to go to: from the shell's, or ~
	}
	// AskFolders asks for the folders path, being typed, may go on to.
	AskFolders struct {
		Asks
		Path string `json:"path"`
	}
	// Explain asks what the man pages say of Word, which may go on from
	// Command, the text before it.
	Explain struct {
		Asks
		Command string `json:"command"`
		Word    string `json:"word"`
	}
	AskVariables struct{}
	EOF          struct{}
	// Colors are the client's text and background, #rrggbb.
	Colors struct {
		Fg string `json:"fg"`
		Bg string `json:"bg"`
	}
	AskLines struct {
		Asks
		CellOf
		From int `json:"from"`
		To   int `json:"to"`
	}
	Find struct {
		Asks
		Query string `json:"query"`
	}
)

func (Run) requestType() string          { return "run" }
func (Input) requestType() string        { return "input" }
func (Interrupt) requestType() string    { return "interrupt" }
func (Suspend) requestType() string      { return "suspend" }
func (Stop) requestType() string         { return "stop" }
func (Resize) requestType() string       { return "resize" }
func (AskHistory) requestType() string   { return "history" }
func (Complete) requestType() string     { return "complete" }
func (Suggest) requestType() string      { return "suggest" }
func (PagerAction) requestType() string  { return "pager" }
func (Move) requestType() string         { return "dir" }
func (AskFolders) requestType() string   { return "folders" }
func (Explain) requestType() string      { return "explain" }
func (AskVariables) requestType() string { return "variables" }
func (EOF) requestType() string          { return "eof" }
func (Colors) requestType() string       { return "colors" }
func (AskLines) requestType() string     { return "lines" }
func (Find) requestType() string         { return "find" }

// requests are the types of requests, by the type each has on the wire.
var requests = byType(
	Run{}, Input{}, Interrupt{}, Suspend{}, Stop{}, Resize{}, AskHistory{},
	Complete{}, Suggest{}, PagerAction{}, Move{}, AskFolders{}, Explain{},
	AskVariables{}, EOF{}, Colors{}, AskLines{}, Find{},
)

func byType(all ...Request) map[string]reflect.Type {
	m := map[string]reflect.Type{}
	for _, r := range all {
		m[r.requestType()] = reflect.TypeOf(r)
	}
	return m
}

// Updates.

type (
	// Host is what the client is told of the host, before all else.
	Host struct {
		Name    string `json:"name,omitempty"`    // this machine's, if the user is at another
		Home    string `json:"home,omitempty"`    // the user's home folder
		Desktop bool   `json:"desktop,omitempty"` // files open where the user sees them
		Editor  string `json:"editor,omitempty"`  // the name of the user's editor there
		// Scripts are the extensions of text files that opening could run.
		Scripts []string `json:"scripts,omitempty"`
	}
	Hello struct {
		Version  int    `json:"version"`
		Session  string `json:"session,omitempty"`  // to attach to again
		Attached bool   `json:"attached,omitempty"` // the session as it is follows
		Shell    string `json:"shell"`
		Dir      string `json:"dir"`
		Log      string `json:"log,omitempty"` // how to run console log there
	}
	// Command is a command run before the client joined, or by another.
	Command struct {
		ID      int    `json:"id"`
		Command string `json:"command"`
		Dir     string `json:"dir,omitempty"`
		Started int64  `json:"started"`         // ms since the epoch
		Ended   int64  `json:"ended,omitempty"` // with Code, if it has
		Code    *int   `json:"code,omitempty"`
		New     bool   `json:"new,omitempty"` // another client just ran it
	}
	// Output is what a program wrote to the full screen.
	Output struct {
		ID     int    `json:"id"`
		Stream string `json:"stream"`
		Data   string `json:"data"`
	}
	Cell struct {
		CellOf
		Stream      string     `json:"stream"`                // "stdout" | "stderr" | "pager" | "stdin"
		Page        bool       `json:"page,omitempty"`        // it starts a page
		Interactive bool       `json:"interactive,omitempty"` // a terminal's, typing and all
		Lead        lines.Line `json:"lead,omitempty"`        // the prompt its input follows
	}
	Lines struct {
		CellOf
		From    int          `json:"from"` // the first's number
		Content []lines.Line `json:"content,omitempty"`
	}
	Live struct {
		CellOf
		Content []lines.Line `json:"content,omitempty"`
		Cursor  [2]int       `json:"cursor"` // row, column
	}
	// Footer is a command's footer, all of it, or that it has none.
	Footer struct {
		ID      int          `json:"id"`
		Content []lines.Line `json:"content,omitempty"`
	}
	Dropped struct {
		CellOf
		From int `json:"from"` // the first line still kept
	}
	Exit struct {
		ID     int    `json:"id"`
		Code   int    `json:"code"`
		Dir    string `json:"dir"`
		Unread string `json:"unread,omitempty"` // lines typed to it that it didn't read
	}
	// Clear: a command cleared the terminal, scrollback and all; for a client
	// that joins, after its output.
	Clear struct {
		ID int `json:"id"`
	}
	Mode struct {
		ID         int  `json:"id"`
		Echo       bool `json:"echo"`
		Canonical  bool `json:"canonical"`
		LineEditor bool `json:"lineEditor"` // it reads lines in a line editor we drive
		Waiting    bool `json:"waiting"`    // for a line
	}
	// Terminal is the terminal's size, and whether the client is the active
	// one, which last used the shell, and whose size it is.
	Terminal struct {
		Cols   uint16 `json:"cols"`
		Rows   uint16 `json:"rows"`
		Active bool   `json:"active"`
	}
	Screen struct {
		ID        int  `json:"id"`
		Alternate bool `json:"alternate"`
	}
	// Keys is how the program wants keys and pastes sent.
	Keys struct {
		ID             int  `json:"id"`
		AppCursor      bool `json:"appCursor"`
		BracketedPaste bool `json:"bracketedPaste"`
	}
	Job struct {
		ID   int    `json:"id"`
		Pgid int    `json:"pgid"`
		Name string `json:"name,omitempty"`
	}
	History struct {
		ID      int      `json:"id,omitempty"` // the program's, if not the shell's
		Entries []string `json:"entries,omitempty"`
	}
	Completions struct {
		Answers
		Word  string             `json:"word,omitempty"`
		Items []shell.Completion `json:"items,omitempty"`
	}
	Suggestion struct {
		Answers
		Data string `json:"data,omitempty"`
	}
	Pager struct {
		ID    int    `json:"id"`
		State string `json:"state"`
		Lines int    `json:"lines"`
	}
	Dir struct {
		Dir string `json:"dir"`
	}
	// Browse is a web page a program asked to open, in the user's browser.
	Browse struct {
		ID  int    `json:"id"`
		URL string `json:"url"`
	}
	Range struct {
		Answers
		Content []lines.Line `json:"content,omitempty"`
		Message string       `json:"message,omitempty"` // why there are none
	}
	FoundIn struct {
		Answers
		Found []Found `json:"found,omitempty"`
	}
	Status struct {
		Status []Shown `json:"status,omitempty"` // all there are
		Root   string  `json:"root,omitempty"`   // the top folder of the repo the shell's in
		// Whether Move has a folder to go to.
		Back    bool `json:"back,omitempty"`
		Forward bool `json:"forward,omitempty"`
	}
	// Activity is what a program says it's doing, or that none says.
	Activity struct {
		State    string `json:"state,omitempty"`    // "idle" | "working" | "blocked" | "done" | "error", or "" for none
		Kind     string `json:"kind,omitempty"`     // if blocked, on what: "permission" | "question" | "auth"
		Text     string `json:"text,omitempty"`     // a line on it
		Progress *int   `json:"progress,omitempty"` // in percent, if it's known
		Since    int64  `json:"since,omitempty"`    // ms since the epoch
	}
	// Explained is what they say, a paragraph to a line; or nothing.
	Explained struct {
		Answers
		Of   string `json:"of,omitempty"` // as they have it: "-x, --extract"
		Text string `json:"text,omitempty"`
		Page string `json:"page,omitempty"` // "tar(1)"
	}
	Folders struct {
		Answers
		Folders []string `json:"folders,omitempty"` // as path was typed: ~/src, ../src
	}
	// Variables are the shell's, by name: those exported, and those set since it started.
	Variables struct {
		Variables []shell.Variable `json:"variables,omitempty"`
	}
	Closed struct {
		Code int `json:"code"`
	}
	// Gone says the session can't be attached to, or no longer is.
	Gone struct {
		Message string `json:"message"`
	}
	Error struct {
		ID      int    `json:"id,omitempty"` // the command it's about, if any
		Message string `json:"message"`
	}
)

// Shown is a status as the client shows it.
type Shown struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Icon string `json:"icon,omitempty"` // what it's of: "vcs", "python", "nix" or "container"
}

// Found is a line with what was looked for in it, count times: final line
// line of a cell, or after them, live line line - final lines.
type Found struct {
	ID    int `json:"id"`
	Cell  int `json:"cell"`
	Line  int `json:"line"`
	Count int `json:"count"`
}

func (Host) updateType() string        { return "host" }
func (Hello) updateType() string       { return "hello" }
func (Command) updateType() string     { return "command" }
func (Output) updateType() string      { return "output" }
func (Cell) updateType() string        { return "cell" }
func (Lines) updateType() string       { return "lines" }
func (Live) updateType() string        { return "live" }
func (Footer) updateType() string      { return "footer" }
func (Dropped) updateType() string     { return "dropped" }
func (Exit) updateType() string        { return "exit" }
func (Clear) updateType() string       { return "clear" }
func (Mode) updateType() string        { return "mode" }
func (Terminal) updateType() string    { return "terminal" }
func (Screen) updateType() string      { return "screen" }
func (Keys) updateType() string        { return "keys" }
func (Job) updateType() string         { return "job" }
func (History) updateType() string     { return "history" }
func (Completions) updateType() string { return "completions" }
func (Suggestion) updateType() string  { return "suggestion" }
func (Pager) updateType() string       { return "pager" }
func (Dir) updateType() string         { return "dir" }
func (Browse) updateType() string      { return "browse" }
func (Range) updateType() string       { return "range" }
func (FoundIn) updateType() string     { return "found" }
func (Status) updateType() string      { return "status" }
func (Activity) updateType() string    { return "activity" }
func (Folders) updateType() string     { return "folders" }
func (Explained) updateType() string   { return "explained" }
func (Variables) updateType() string   { return "variables" }
func (Closed) updateType() string      { return "closed" }
func (Gone) updateType() string        { return "gone" }
func (Error) updateType() string       { return "error" }

// Type is an update's type, as it's sent.
func Type(u Update) string { return u.updateType() }

// Encode is an update as it's sent: a JSON object, its type first.
func Encode(u Update) ([]byte, error) {
	body, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	head := fmt.Sprintf(`{"type":%q`, u.updateType())
	if len(body) > 2 { // not {}
		head += ","
	}
	return append([]byte(head), body[1:]...), nil
}

// DecodeRequest reads a request as it's sent, into a pointer to its struct. A
// *json.SyntaxError is for one that isn't JSON.
func DecodeRequest(data []byte) (Request, error) {
	var head struct{ Type string }
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	t, ok := requests[head.Type]
	if !ok {
		return nil, fmt.Errorf("unknown request type %q", head.Type)
	}
	r := reflect.New(t).Interface().(Request)
	if err := json.Unmarshal(data, r); err != nil {
		return nil, err
	}
	return r, nil
}
