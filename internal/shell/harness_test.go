package shell

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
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
	runKeeper()
	os.Exit(m.Run())
}

// harness runs commands in a session, and answers questions about them. It
// numbers commands and requests as they come, from 1.
type harness struct {
	t    *testing.T
	s    *Shell
	home string
	// The shell writes escape sequences around commands, which are left out.
	noisy bool
	last  int                       // the last number given
	out   map[int]map[string]string // by command and stream
	log   []Event
}

// files are what's in a home at first, by name: a folder's ends with a slash.
type files map[string]string

// newHome makes a home for a session, with files in it.
func newHome(t *testing.T, fs files) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir()) // a Mac's has one in it
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range fs {
		path := filepath.Join(home, name)
		if strings.HasSuffix(name, "/") {
			err = os.MkdirAll(path, 0o755)
		} else if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			err = os.WriteFile(path, []byte(text), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// start starts a session with a shell, by name, in a new home.
func start(t *testing.T, shell string) *harness {
	t.Helper()
	return startWith(t, Options{Shell: shell})
}

// startIn starts a session with a shell, by name, in a home.
func startIn(t *testing.T, shell, home string) *harness {
	t.Helper()
	return startWith(t, Options{Shell: shell, Dir: home})
}

// startWith starts a session, and waits until it's ready.
func startWith(t *testing.T, opts Options) *harness {
	t.Helper()
	h := open(t, opts)
	until(h, func(Ready) bool { return true })
	return h
}

// open starts a session: with bash, if opts has no Shell; in a new home, if it
// has no Dir; whose $HOME is that, if it has no Env. It skips the test if
// there's no such shell.
func open(t *testing.T, opts Options) *harness {
	t.Helper()
	noisy := opts.Shell == "fish" || opts.Shell == "pwsh" || runtime.GOOS == "windows"
	if opts.Shell != "" {
		opts.Shell = shellPath(t, opts.Shell)
	}
	if opts.Dir == "" {
		opts.Dir = newHome(t, nil)
	}
	if opts.Env == nil {
		opts.Env = testEnv(opts.Dir)
	}
	s, err := Start(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return &harness{t: t, s: s, home: opts.Dir, noisy: noisy, out: map[int]map[string]string{}}
}

// shellPath is a shell's path, or its name on $PATH: fish may be $FISH, and ash
// is BusyBox by that name.
func shellPath(t *testing.T, shell string) string {
	t.Helper()
	program := shell
	switch shell {
	case "fish":
		program = cmp.Or(os.Getenv("FISH"), "fish")
	case "ash":
		program = "busybox"
	}
	path, err := Find(program)
	if err != nil {
		t.Skip("no " + program)
	}
	if shell != "ash" {
		return program
	}
	link := filepath.Join(t.TempDir(), "ash")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	return link
}

// next is a number for a command or request.
func (h *harness) next() int {
	h.last++
	return h.last
}

// begin starts a command, and returns its number.
func (h *harness) begin(cmd string) int {
	h.t.Helper()
	id := h.next()
	if err := h.s.Run(id, cmd); err != nil {
		h.t.Fatal(err)
	}
	return id
}

// result is how a command ended, and what it wrote.
type result struct {
	Exit
	stdout, stderr string
}

// exit waits for a command to end.
func (h *harness) exit(id int) result {
	h.t.Helper()
	e := until(h, func(e Exit) bool { return e.ID == id })
	return result{e, h.stdout(id), h.out[id]["stderr"]}
}

// run runs a command to its end.
func (h *harness) run(cmd string) result {
	h.t.Helper()
	return h.exit(h.begin(cmd))
}

// step is a command, and what it should write and exit with.
type step struct {
	cmd, stdout string
	stderr      string // only part of it, unless it ends in a newline
	code        int
}

// check runs commands, one after another, and checks what each does.
func (h *harness) check(steps ...step) {
	h.t.Helper()
	for _, want := range steps {
		got := h.run(want.cmd)
		stderr := got.stderr == want.stderr
		if want.stderr != "" && !strings.HasSuffix(want.stderr, "\n") {
			stderr = strings.Contains(got.stderr, want.stderr)
		}
		if got.stdout != want.stdout || !stderr || got.Code != want.code {
			h.t.Errorf("%.80q: %d %q %q, want %d %q %q", want.cmd, got.Code, got.stdout, got.stderr, want.code, want.stdout, want.stderr)
		}
	}
}

// alive checks that the shell still runs commands.
func (h *harness) alive() {
	h.t.Helper()
	h.check(step{cmd: "echo alive", stdout: "alive\r\n"})
}

// stdout is a command's so far: 0's is what was written outside commands.
func (h *harness) stdout(id int) string {
	out := h.out[id]["stdout"]
	if h.noisy {
		out = escapes.ReplaceAllString(out, "")
	}
	return out
}

// escapes matches terminal escape sequences, as fish writes around commands
// (color resets, character sets, OSC 133 marks), and .NET (modes, queries).
var escapes = regexp.MustCompile(`\x1b(\[[0-9;?]*[a-zA-Z]|\][^\x07\x1b]*(\x07|\x1b\\)|[ -/][0-~]|[=>])`)

// input types to a command.
func (h *harness) input(id int, data string) {
	h.t.Helper()
	if err := h.s.Input(id, data); err != nil {
		h.t.Fatal(err)
	}
}

// job waits for a command to run a program.
func (h *harness) job(id int, name string) {
	h.t.Helper()
	until(h, func(e Job) bool { return e.ID == id && e.Name == name })
}

// mode waits for a command to read its input a way.
func (h *harness) mode(id int, reads func(Mode) bool) {
	h.t.Helper()
	until(h, func(e Mode) bool { return e.ID == id && reads(e) })
}

func readsKeys(e Mode) bool   { return !e.Canonical }
func readsSecret(e Mode) bool { return !e.Echo && e.Canonical }
func inReadline(e Mode) bool  { return e.LineEditor }

// complete is the shell's completions of the last word of before.
func (h *harness) complete(before string) Completions {
	h.t.Helper()
	req := h.next()
	if err := h.s.Complete(req, 0, before); err != nil {
		h.t.Fatal(err)
	}
	return until(h, func(e Completions) bool { return e.Req == req })
}

// suggested is fish's suggestion for line.
func (h *harness) suggested(line string) string {
	h.t.Helper()
	req := h.suggest(line)
	return until(h, func(e Suggestion) bool { return e.Req == req }).Line
}

// suggest asks for fish's suggestion for line.
func (h *harness) suggest(line string) (req int) {
	h.t.Helper()
	req = h.next()
	if err := h.s.Suggest(req, line); err != nil {
		h.t.Fatal(err)
	}
	return req
}

// history checks the shell's history.
func (h *harness) history(want ...string) {
	h.t.Helper()
	if err := h.s.History(); err != nil {
		h.t.Fatal(err)
	}
	if got := until(h, func(History) bool { return true }).Entries; !slices.Equal(got, want) {
		h.t.Errorf("history %q, want %q", got, want)
	}
}

// read is what's in a file in the home.
func (h *harness) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(h.home, name))
	return string(b)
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
			if os.Getenv("CONHOST_TRACE") != "" {
				all := make([]byte, 1<<20)
				h.t.Logf("GOROUTINES\n%s", all[:runtime.Stack(all, true)])
			}
			h.t.Fatalf("timed out; events: %+v", h.log)
		}
	}
}

// told waits for an event of type E that matches, unless there has been one: those of
// a command's end come in any order.
func told[E Event](h *harness, match func(E) bool) {
	h.t.Helper()
	if !seen(h, match) {
		until(h, match)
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
