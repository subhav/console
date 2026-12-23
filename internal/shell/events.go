package shell

// EventKind says which fields of an Event are set.
type EventKind int

const (
	// Ready: the shell has started. Dir is set.
	Ready EventKind = iota
	// Output: ID (0 for output outside any command), Stream and Data are set.
	Output
	// Exit: command ID finished. Code and Dir are set, and Data to the lines
	// typed to it that it didn't read.
	Exit
	// Mode: command ID's terminal changed its line discipline. Echo and
	// Canonical are set. A command's terminal starts with both on.
	// LineEditor is set when it reads a line in a line editor we drive
	// (readline), so input to it is lines, as in canonical mode, though
	// its terminal is raw. Waiting is set while a program waits for a line,
	// which is why it's quiet, rather than working on something.
	Mode
	// Closed: the shell exited. Code is set. No events follow.
	Closed
	// Screen: the program running as command ID switched to or from the
	// full screen: the alternate one, or as top does. Alternate is set. It
	// follows the Output that includes the switch.
	Screen
	// Keys: the program running as command ID changed how it wants keys and
	// pastes sent. KeyModes is set. It follows the Output that includes the
	// change. A command starts with the zero KeyModes.
	Keys
	// Job: the terminal's foreground process group changed while command ID
	// runs. Pgid and Name are set; Pgid is 0 when the shell itself is in the
	// foreground, running a builtin, function or loop. The shell gives each
	// pipeline its own group, so a command can go through several. It's
	// polled, so short-lived groups may never be reported.
	Job
	// History: the shell's history, oldest first, answering History().
	History
	// Completions: candidates answering Complete(Req, ...). Word is the end
	// of the command line they replace, as typed; each Completion says what
	// to put in its place.
	Completions
	// Pager: command ID's output went to the pager (Options.Pager), and its
	// reading changed State: "open" (Output with Stream "pager" follows),
	// "paused" (read as far as wanted; PagerMore reads on), "end" (read to
	// the end) or "closed" (PagerClose, or another command ran, before the
	// end). Lines counts the lines read. PagerSearch is answered with
	// "found" (Lines is the matching line) or "notfound".
	Pager
	// Suggestion: answers Suggest(Req, ...). Data is the suggested command
	// line, which starts with the one given, or "" for none.
	Suggestion
	// Stuck: the shell hasn't said it's ready StartTimeout after starting,
	// as when a startup file waits for something. Data is the end of what
	// it wrote, to its terminal (fish's is otherwise never shown) and its
	// stderr. Ready may still follow.
	Stuck
	// Dir: the shell went back or forward through the directories it's been
	// in, or to another, answering Move or GoTo. Dir is set.
	Dir
	// Browse: a program asked to open a web page, through $BROWSER
	// (Options.Browser), while command ID ran (0 if none). Data is its URL.
	Browse
	// Vars: the shell's values of Options.Vars changed (or it started), or
	// whether Move has directories to go to (Back, Forward). Vars has each,
	// "" if unset.
	Vars
	// Variables: the shell's variables, by name, answering Variables().
	Variables
)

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

// Event is something that happened in a session. Its Kind says which other
// fields are set.
type Event struct {
	Kind      EventKind
	ID        int
	Req       int    // Completions, Suggestion: the request answered
	Stream    string // "stdout", "stderr", "pager", or "stdin": input, echoed by us
	Data      string
	Code      int
	Dir       string
	Echo      bool
	Canonical bool
	// LineEditor: see Mode.
	LineEditor bool
	Waiting    bool
	Alternate  bool
	KeyModes   KeyModes
	Pgid       int
	Name       string // the group leader's command name, if known
	Entries    []string
	Word       string
	Items      []Completion
	State      string
	Lines      int
	Vars       map[string]string
	Back       bool
	Forward    bool
	Variables  []Variable
}
