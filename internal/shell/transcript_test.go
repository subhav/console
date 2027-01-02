package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Transcripts, testdata/*.txt, are sessions as text: what's done in one, and
// what comes of it.
//
//	== A name, for a session with each of some shells
//	shells zsh ash          those; before the first name, the file's; or all
//	write notes.txt         a file in its home, with the indented lines
//	  its text
//	rc                      the shell's startup file
//	  PS1='> '
//	startup                 what's written outside commands, if anything
//
//	$ read x; echo "hi $x"  runs a command, with the indented lines, if any
//	< Name: \c              a cell of its output
//	type bob\n              types, with Go's escapes
//	> bob                   a cell that shows what was typed
//	< hi bob
//	x a warning             a cell on stderr. When it comes, among the others,
//	                        isn't checked: it's another pipe
//	exit 1                  its status, if not 0; ... is any but 0
//	in ~/src                where it leaves the shell
//	unread ls               a line typed, but not read
//
// A cell's further lines are indented. While a command runs, once
// what's above is there:
//
//	wait                    till it has started; or runs a program, by name;
//	                        or reads keys, or a secret
//	pause 200ms
//	^C, stop
//	  got it                more of the cell above, if what's done starts none
//
// Between commands, with the answer indented:
//
//	complete ls [my]        completions of the last word, in brackets; each a
//	  my dir/ => my\ dir/ +  label, what it inserts if that's not the same, + if
//	  my file -- a file     no space follows, and a description
//	suggest ls              fish's suggestion
//	history
//	read notes.txt
//	back, forward           through the folders it has been in
//	^D, closed 1            ends the shell; its status as it has
//
// In a cell, ... is anything in a line, or, alone, any lines, or no cell; \c at
// the end is no newline; \n, alone, an empty line; and ~ the home.
func TestTranscripts(t *testing.T) {
	paths, _ := filepath.Glob(transcripts)
	if len(paths) == 0 {
		t.Fatal("no transcripts")
	}
	for _, path := range paths {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".txt"), func(t *testing.T) {
			for _, c := range readTranscripts(t, path) {
				t.Run(c.name, func(t *testing.T) { each(t, c.play, c.shells...) })
			}
		})
	}
}

type transcript struct {
	name   string
	shells []string
	lines  []line
}

// line is a word and the rest of it, and the lines indented under it.
type line struct {
	at         string // file:line
	word, rest string
	under      []string
}

func readTranscripts(t *testing.T, path string) (cases []*transcript) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	all := &transcript{} // what's before the first
	c := all
	for n, s := range strings.Split(string(text), "\n") {
		l := line{at: fmt.Sprintf("%s:%d", path, n+1)}
		l.word, l.rest, _ = strings.Cut(s, " ")
		under, indented := strings.CutPrefix(s, "  ")
		switch {
		case s == "" || l.word == "#":
		case l.word == "==":
			c = &transcript{name: l.rest, shells: all.shells}
			cases = append(cases, c)
		case l.word == "shells":
			c.shells = strings.Fields(l.rest)
		case c == all || indented && len(c.lines) == 0:
			t.Fatalf("%s: out of place", l.at)
		case indented:
			last := &c.lines[len(c.lines)-1]
			last.under = append(last.under, under)
		default:
			c.lines = append(c.lines, l)
		}
	}
	return cases
}

// player plays a transcript.
type player struct {
	*harness
	line line // the one being played

	id   int    // of the command that runs, or 0
	at   string // its line
	want expected

	outside string // what should be written outside commands
}

// expected is what a command should do, as far as its transcript has said.
type expected struct {
	cells       cells // but those on stderr
	err, unread string
	code        int
	dir         string // if said
}

// cell is output, or what was typed, in a row.
type cell struct {
	mark string // < or >
	text string
}

type cells []cell

// String has cells as transcripts do.
func (cs cells) String() string {
	var b strings.Builder
	for _, c := range cs {
		mark, text := c.mark, c.text
		if !strings.HasSuffix(text, "\n") {
			text += "\\c\n"
		}
		for line := range strings.Lines(text) {
			if line == "\n" {
				line = "\\n\n"
			}
			b.WriteString(mark + " " + line)
			mark = " "
		}
	}
	return b.String()
}

// match reports whether got is as wanted.
func (want cells) match(got cells) bool {
	for _, w := range want {
		if len(got) > 0 && got[0].mark == w.mark && matches(w.text, got[0].text) {
			got = got[1:]
		} else if !matches(w.text, "") {
			return false
		}
	}
	return len(got) == 0
}

func (c *transcript) play(t *testing.T, shell string) {
	fs := files{}
	lines := c.lines
	for ; len(lines) > 0; lines = lines[1:] {
		name := lines[0].rest
		if lines[0].word == "rc" {
			name = rcfile[strings.TrimSuffix(filepath.Base(shell), ".exe")]
		} else if lines[0].word != "write" {
			break
		}
		fs[name] = strings.Join(append(lines[0].under, ""), "\n")
	}
	p := &player{harness: startIn(t, shell, newHome(t, fs))}
	played := false
	defer func() {
		if !played { // but gave up
			t.Errorf("%s: so far: %s", p.line.at, differ(p.want.cells, p.cells(p.id)))
		}
	}()
	for _, p.line = range lines {
		p.play()
	}
	p.finish()
	played = true
	if got := p.shown(p.out[0]["stdout"]) + p.errors(0); !matches(p.outside, got) {
		t.Errorf("outside commands: %s", differ(p.outside, got))
	}
}

func (p *player) play() {
	p.t.Helper()
	l := p.line
	switch l.word {
	case "startup":
		p.outside = wanted(l.under...)
	case "$":
		p.finish()
		p.id, p.at = p.begin(strings.TrimSuffix(l.text(), "\n")), l.at
		p.want = expected{}
	case "<", ">":
		p.want.cells = append(p.want.cells, cell{l.word, l.text()})
	case "x":
		p.want.err += l.text()
	case "exit":
		p.want.code = -1
		if l.rest != "..." {
			p.want.code = p.number(l.rest)
		}
	case "in":
		p.want.dir = l.rest
	case "unread":
		p.want.unread += l.rest + "\n"
	case "wait", "pause", "type", "^C", "stop":
		if p.id == 0 {
			p.t.Fatalf("%s: no command is running", l.at)
		}
		p.await(func() bool { return p.want.cells.match(p.cells(p.id)) })
		p.act()
	case "^D":
		p.finish()
		if err := p.s.EOF(); err != nil {
			p.t.Fatal(err)
		}
	case "closed":
		p.id = 0 // which ended with it
		if e := until(p.harness, func(Closed) bool { return true }); e.Code != p.number(l.rest) {
			p.t.Errorf("%s: closed with %d", l.at, e.Code)
		}
	default:
		p.finish()
		if want, got := wanted(l.under...), p.ask(); !matches(want, got) {
			p.t.Errorf("%s: %s", l.at, differ(want, got))
		}
	}
}

// act does something to the command that runs.
func (p *player) act() {
	p.t.Helper()
	what := p.line.rest
	switch p.line.word {
	case "type":
		s, err := strconv.Unquote(`"` + what + `"`)
		if err != nil {
			p.t.Fatalf("%s: %v", p.line.at, err)
		}
		p.input(p.id, s)
	case "^C":
		p.s.Interrupt(p.id)
	case "stop":
		p.s.Stop(p.id)
	case "pause":
		d, err := time.ParseDuration(what)
		if err != nil {
			p.t.Fatalf("%s: %v", p.line.at, err)
		}
		time.Sleep(d)
	case "wait":
		p.await(func() bool {
			mode, job := latest[Mode](p.harness), latest[Job](p.harness)
			switch what {
			case "keys":
				return mode.ID == p.id && readsKeys(mode)
			case "secret":
				return mode.ID == p.id && readsSecret(mode)
			default:
				return job.ID == p.id && (what == "" || job.Name == what)
			}
		})
	}
	if more := wanted(p.line.under...); more != "" {
		if len(p.want.cells) == 0 {
			p.t.Fatalf("%s: more of no cell", p.line.at)
		}
		p.want.cells[len(p.want.cells)-1].text += more
	}
}

// await waits for something to be so, by the events there have been.
func (p *player) await(so func() bool) {
	p.t.Helper()
	if !so() {
		until(p.harness, func(Event) bool { return so() })
	}
}

// latest is the last event of type E so far.
func latest[E Event](h *harness) (e E) {
	if es := logged[E](h); len(es) > 0 {
		e = es[len(es)-1]
	}
	return e
}

// ask asks the shell something between commands, for its answer.
func (p *player) ask() string {
	p.t.Helper()
	l := p.line
	var got []string
	switch l.word {
	case "back", "forward":
		if err := p.s.Move(l.word == "back"); err != nil {
			p.t.Fatal(err)
		}
		got = []string{until(p.harness, func(Dir) bool { return true }).Dir}
	case "history":
		if err := p.s.History(); err != nil {
			p.t.Fatal(err)
		}
		for _, e := range until(p.harness, func(History) bool { return true }).Entries {
			got = append(got, strings.ReplaceAll(e, "\n", `\n`))
		}
	case "complete":
		before, word, _ := strings.Cut(strings.TrimSuffix(l.rest, "]"), "[")
		e := p.complete(before + word)
		if e.Word != word {
			p.t.Errorf("%s: completes %q", l.at, e.Word)
		}
		for _, c := range e.Items {
			s := c.Label
			if c.Insert != c.Label {
				s += " => " + c.Insert
			}
			if c.NoSpace {
				s += " +"
			}
			if c.Detail != "" {
				s += " -- " + c.Detail
			}
			got = append(got, s)
		}
	case "suggest":
		if s := p.suggested(l.rest); s != "" {
			got = []string{s}
		}
	case "read":
		return p.shown(p.read(l.rest))
	default:
		p.t.Fatalf("%s: what's %q?", l.at, l.word)
	}
	return p.shown(strings.Join(append(got, ""), "\n"))
}

// finish waits for the command that runs, if one does, to end, and checks what
// it did.
func (p *player) finish() {
	p.t.Helper()
	if p.id == 0 {
		return
	}
	e := p.exit(p.id)
	if e.Code != p.want.code && (p.want.code != -1 || e.Code == 0) {
		p.t.Errorf("%s: exit %d, want %d", p.at, e.Code, p.want.code)
	}
	if dir := p.shown(e.Dir); p.want.dir != "" && dir != p.want.dir {
		p.t.Errorf("%s: left in %s, want %s", p.at, dir, p.want.dir)
	}
	if got := p.cells(p.id); !p.want.cells.match(got) {
		p.t.Errorf("%s: %s", p.at, differ(p.want.cells, got))
	}
	for _, c := range []struct{ what, got, want string }{
		{"stderr", p.errors(p.id), p.want.err},
		{"unread", e.Unread, p.want.unread},
	} {
		if !matches(c.want, c.got) {
			p.t.Errorf("%s: %s: %s", p.at, c.what, differ(c.want, c.got))
		}
	}
	p.id = 0
}

// cells is what there has been of a command, but for its stderr.
func (p *player) cells(id int) (cs cells) {
	marks := map[string]string{"stdout": "<", "stdin": ">"}
	for _, e := range logged[Output](p.harness) {
		mark := marks[e.Stream]
		if e.ID != id || mark == "" {
			continue
		}
		if len(cs) == 0 || cs[len(cs)-1].mark != mark {
			cs = append(cs, cell{mark: mark})
		}
		cs[len(cs)-1].text += e.Data
	}
	for i := range cs {
		cs[i].text = p.shown(cs[i].text)
	}
	return slices.DeleteFunc(cs, func(c cell) bool { return c.text == "" })
}

func (p *player) errors(id int) string { return p.shown(p.harness.out[id]["stderr"]) }

var controls = regexp.MustCompile(`[\x00-\x09\x0b-\x1f]`)

// shown is text as transcripts have it.
func (p *player) shown(s string) string {
	if p.noisy {
		s = escapes.ReplaceAllString(s, "")
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), p.home, "~")
	if home := filepath.ToSlash(p.home); home != p.home { // on Windows, as folders are told
		s = strings.ReplaceAll(s, home, "~")
		s = strings.ReplaceAll(s, "/"+strings.ToLower(home[:1])+home[2:], "~") // and in MSYS2
	}
	return controls.ReplaceAllStringFunc(s, func(c string) string { return strings.Trim(strconv.Quote(c), `"`) })
}

func (p *player) number(s string) int {
	p.t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		p.t.Fatalf("%s: %v", p.line.at, err)
	}
	return n
}

// text is the line's, and of those under it, without its word.
func (l line) text() string { return wanted(append([]string{l.rest}, l.under...)...) }

// wanted is a transcript's lines as text.
func wanted(lines ...string) (text string) {
	for _, l := range lines {
		s, unended := strings.CutSuffix(l, `\c`)
		if s == `\n` {
			s = ""
		}
		text += s
		if !unended {
			text += "\n"
		}
	}
	return text
}

var (
	anyLines = regexp.MustCompile(`(?m)^\\\.\\\.\\\.\n`) // ..., quoted
	anyText  = regexp.MustCompile(`\\\.\\\.\\\.`)
)

// matches reports whether got is as wanted.
func matches(want, got string) bool {
	if !strings.Contains(want, "...") {
		return got == want
	}
	re := anyLines.ReplaceAllString(regexp.QuoteMeta(want), `(?:.*\n)*`)
	return regexp.MustCompile("^" + anyText.ReplaceAllString(re, ".*") + "$").MatchString(got)
}

func differ(want, got any) string { return fmt.Sprintf("got\n%s\nwant\n%s", got, want) }

func TestMatches(t *testing.T) {
	for _, c := range []struct {
		want, got string
		matches   bool
	}{
		{"a\n", "a\n", true},
		{"a\n", "a\nb\n", false},
		{"a...c\n", "abc\n", true},
		{"a...c\n", "a\nc\n", false},
		{"a\n...\nb\n", "a\nb\n", true},
		{"a\n...\nb\n", "a\n1\n2\nb\n", true},
		{"a\n...\nb\n", "a\n1\n2\n", false},
		{"a.*...\n", "abc\n", false},
	} {
		if got := matches(c.want, c.got); got != c.matches {
			t.Errorf("%q, %q: %v", c.want, c.got, got)
		}
	}
}
