package shell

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
		Stream string // "stdout" or "stderr"
		Data   string
	}

	// Exit: command ID finished.
	Exit struct {
		ID   int
		Code int
		Dir  string
	}

	// Closed: the shell exited. No events follow.
	Closed struct{ Code int }
)

func (Ready) Command() int    { return 0 }
func (e Output) Command() int { return e.ID }
func (e Exit) Command() int   { return e.ID }
func (Closed) Command() int   { return 0 }
