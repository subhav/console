package shell

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/raggedy/console/internal/browse"
	"github.com/raggedy/console/internal/pager"
)

// The test binary is also the pager and browser its sessions use.
func TestMain(m *testing.M) {
	if pager.Invoked() {
		os.Exit(pager.Main())
	}
	if browse.Invoked() {
		os.Exit(browse.Main(os.Args))
	}
	os.Exit(m.Run())
}

// harness collects a session's events and answers questions about them.
type harness struct {
	t   *testing.T
	s   *Session
	out map[int]map[string]string // by command and stream
	log []Event
}

// start starts a session with bash, in a new home.
func start(t *testing.T) *harness {
	t.Helper()
	return startWith(t, Options{Dir: t.TempDir()})
}

// startWith starts a session, and waits until it's ready.
func startWith(t *testing.T, opts Options) *harness {
	t.Helper()
	h := open(t, opts)
	until(h, func(Ready) bool { return true })
	return h
}

// open starts a session with opts, and unless they say otherwise, opts.Dir as
// $HOME. It skips the test if there's no such shell.
func open(t *testing.T, opts Options) *harness {
	t.Helper()
	if opts.Shell != "" {
		if _, err := exec.LookPath(opts.Shell); err != nil {
			t.Skip("no " + opts.Shell)
		}
	}
	if opts.Env == nil {
		opts.Env = []string{"HOME=" + opts.Dir, "PATH=" + os.Getenv("PATH")}
	}
	s, err := Start(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return &harness{t: t, s: s, out: map[int]map[string]string{}}
}

// begin starts a command.
func (h *harness) begin(id int, cmd string) {
	h.t.Helper()
	if err := h.s.Run(id, cmd); err != nil {
		h.t.Fatal(err)
	}
}

// exit waits for a command to end.
func (h *harness) exit(id int) Exit {
	h.t.Helper()
	return until(h, func(e Exit) bool { return e.ID == id })
}

// run runs a command to its end.
func (h *harness) run(id int, cmd string) Exit {
	h.t.Helper()
	h.begin(id, cmd)
	return h.exit(id)
}

// text is a command's stdout without escape sequences.
func (h *harness) text(id int) string {
	return escapes.ReplaceAllString(h.out[id]["stdout"], "")
}

// escapes matches terminal escape sequences, which fish writes around
// commands: color resets, character sets, OSC 133 marks.
var escapes = regexp.MustCompile(`\x1b(\[[0-9;?]*[a-zA-Z]|\][^\x07\x1b]*(\x07|\x1b\\)|[ -/][0-~])`)

// complete is the shell's completions of the last word of before.
func (h *harness) complete(req int, before string) Completions {
	h.t.Helper()
	if err := h.s.Complete(req, 0, before); err != nil {
		h.t.Fatal(err)
	}
	return until(h, func(e Completions) bool { return e.Req == req })
}

// history is the shell's history.
func (h *harness) history() []string {
	h.t.Helper()
	if err := h.s.History(); err != nil {
		h.t.Fatal(err)
	}
	return until(h, func(History) bool { return true }).Entries
}

// until consumes events until one of type E matches.
func until[E Event](h *harness, match func(E) bool) E {
	h.t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case e := <-h.s.Events():
			h.got(e)
			if e, ok := e.(E); ok && match(e) {
				return e
			}
		case <-timeout:
			h.t.Fatalf("timed out; events: %+v", h.log)
		}
	}
}

// got notes an event received.
func (h *harness) got(e Event) {
	h.log = append(h.log, e)
	if e, ok := e.(Output); ok {
		if h.out[e.ID] == nil {
			h.out[e.ID] = map[string]string{}
		}
		h.out[e.ID][e.Stream] += e.Data
	}
}

// logged is the events of type E received so far.
func logged[E Event](h *harness) (es []E) {
	for _, e := range h.log {
		if e, ok := e.(E); ok {
			es = append(es, e)
		}
	}
	return es
}

// seen reports whether an event already received matches.
func seen[E Event](h *harness, match func(E) bool) bool {
	return slices.ContainsFunc(logged[E](h), match)
}
