package shell

import "github.com/raggedy/console/internal/vt"

// An Event is something that happened in a shell: one of the types here.
type Event interface {
	// Command is the ID of the command it's about, or 0.
	Command() int
}

type (
	// Ready: the shell has started, in Dir.
	Ready struct{ Dir string }

	// Output is what command ID wrote (0 for output outside any command).
	Output struct {
		ID     int
		Stream string // "stdout", "stderr", "pager", or "stdin": input, echoed by us
		Data   string
	}

	// Exit: command ID finished. Unread is the lines typed to it that it
	// didn't read.
	Exit struct {
		ID     int
		Code   int
		Dir    string
		Unread string
	}

	// Mode: command ID's terminal changed its line discipline. A command's
	// terminal starts with Echo and Canonical on. LineEditor is set when it
	// reads a line in a line editor we drive (readline), so input to it is
	// lines, as in canonical mode, though its terminal is raw. Waiting is set
	// while a program waits for a line, which is why it's quiet, rather than
	// working on something.
	Mode struct {
		ID         int
		Echo       bool
		Canonical  bool
		LineEditor bool
		Waiting    bool
	}

	// Report: a program running as command ID, or in the background (0), says
	// what it's doing.
	Report struct {
		ID     int
		Report vt.Report
	}

	// Closed: the shell exited. No events follow.
	Closed struct{ Code int }

	// Screen: the program running as command ID switched to or from the
	// full screen: the alternate one, or as top does. It follows the Output
	// that includes the switch.
	Screen struct {
		ID        int
		Alternate bool
	}

	// Keys: the program running as command ID changed how it wants keys and
	// pastes sent. It follows the Output that includes the change. A command
	// starts with neither.
	Keys struct {
		ID             int
		AppCursor      bool // application cursor keys (DECCKM, mode 1)
		BracketedPaste bool // pastes between ESC [200~ and ESC [201~ (mode 2004)
	}

	// Job: the terminal's foreground process group changed while command ID
	// runs. Pgid is 0 when the shell itself is in the foreground, running a
	// builtin, function or loop. The shell gives each pipeline its own group,
	// so a command can go through several. It's polled, so short-lived groups
	// may never be reported.
	Job struct {
		ID   int
		Pgid int
		Name string // the group leader's command name, if known
	}

	// History: the shell's history, oldest first, answering History(); or
	// that of the program command ID runs, answering ProgramHistory(ID).
	History struct {
		ID      int
		Entries []string
	}

	// Completions: candidates answering Complete(Req, ...). Word is the end
	// of the command line they replace, as typed; each Completion says what
	// to put in its place.
	Completions struct {
		Req   int
		Word  string
		Items []Completion
	}

	// Pager: command ID's output went to the pager (Options.Pager), and its
	// reading changed State: "open" (Output with Stream "pager" follows),
	// "paused" (read as far as wanted; PagerMore reads on, or once the
	// program has ended, it does by itself), "end" (read to the end) or "closed" (PagerClose, or another command ran, before the
	// end). Lines counts the lines read. PagerSearch is answered with
	// "found" (Lines is the matching line) or "notfound".
	Pager struct {
		ID    int
		State string
		Lines int
	}

	// Suggestion: answers Suggest(Req, ...) with a command line, which starts
	// with the one given, or "" for none.
	Suggestion struct {
		Req  int
		Line string
	}

	// Stuck: the shell hasn't said it's ready StartTimeout after starting,
	// as when a startup file waits for something. Wrote is the end of what
	// it wrote, to its terminal (fish's is otherwise never shown) and its
	// stderr. Ready may still follow.
	Stuck struct{ Wrote string }

	// Dir: the shell went back or forward through the directories it's been
	// in, or to another, answering Move or GoTo: it's now in Dir.
	Dir struct{ Dir string }

	// Browse: a program asked to open a web page, through $BROWSER
	// (Options.Browser), while command ID ran (0 if none).
	Browse struct {
		ID  int
		URL string
	}

	// Vars: the shell's values of Options.Vars changed (or it started), or
	// whether Move has directories to go to. Vars has each, "" if unset.
	Vars struct {
		Vars          map[string]string
		Back, Forward bool
	}

	// Variables: the shell's variables, by name, answering Variables().
	Variables struct{ Variables []Variable }
)

func (Ready) Command() int       { return 0 }
func (e Output) Command() int    { return e.ID }
func (e Exit) Command() int      { return e.ID }
func (e Mode) Command() int      { return e.ID }
func (e Report) Command() int    { return e.ID }
func (Closed) Command() int      { return 0 }
func (e Screen) Command() int    { return e.ID }
func (e Keys) Command() int      { return e.ID }
func (e Job) Command() int       { return e.ID }
func (e History) Command() int   { return e.ID }
func (Completions) Command() int { return 0 }
func (e Pager) Command() int     { return e.ID }
func (Suggestion) Command() int  { return 0 }
func (Stuck) Command() int       { return 0 }
func (Dir) Command() int         { return 0 }
func (e Browse) Command() int    { return e.ID }
func (Vars) Command() int        { return 0 }
func (Variables) Command() int   { return 0 }

// Completion is one candidate for the word being completed.
type Completion struct {
	Label   string `json:"label"`  // as shown: a file name, a command
	Insert  string `json:"insert"` // replaces Word, quoted as needed
	NoSpace bool   `json:"nospace,omitempty"`
	Detail  string `json:"detail,omitempty"` // what it is, if the shell says
}

// Variable is one of the shell's.
type Variable struct {
	Name     string `json:"name"`
	Value    string `json:"value"` // an array's, as the shell would write it
	Exported bool   `json:"exported,omitempty"`
}
