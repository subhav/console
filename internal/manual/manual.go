// Package manual looks up what the system's man pages say of a word of a
// command line: an option, a subcommand or a command.
//
// It reads pages as man shows them, not their source, which comes in several
// languages: there, what explains an option is under it, further in.
package manual

import (
	"context"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Entry is what a page says of something.
type Entry struct {
	Of   string // as the page has it: "-f, --file=ARCHIVE"
	Text string // a paragraph to a line
	Page string // "tar(1)"
}

// Manual is the system's. It keeps the last page read, as one looks at one
// option after another.
type Manual struct {
	mu   sync.Mutex
	last page
}

// runners run the command that's after them, whose the options then are.
var runners = map[string]bool{
	"builtin": true, "command": true, "doas": true, "env": true, "exec": true,
	"nice": true, "nohup": true, "sudo": true, "xargs": true,
}

// Explain looks up word, which follows the words of a command, or is one.
// Without aliases or the shell's own commands, which it doesn't know of.
func (m *Manual) Explain(command []string, word string) (Entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(command) == 0 {
		return m.read(word).summary()
	}
	name := path.Base(command[0])
	var others []string // that aren't options: subcommands, or what it's to work on
	for _, w := range command[1:] {
		if !strings.HasPrefix(w, "-") {
			others = append(others, w)
		}
	}
	switch {
	case !strings.HasPrefix(word, "-"):
		if len(others) > 0 {
			return Entry{}, false
		}
		return m.read(name + "-" + word).summary()
	case runners[name] && len(others) > 0:
		return Entry{}, false
	}
	// A subcommand may come after an option's value: git -C dir log.
	for _, sub := range others[:min(len(others), 2)] {
		if p := m.read(name + "-" + sub); p.lines != nil {
			return p.optionTyped(word)
		}
	}
	return m.read(name).optionTyped(word)
}

// page is a man page, a paragraph to a line; or one there isn't, with none.
type page struct {
	name    string // git-log
	section string // 1
	lines   []string
}

var (
	pageName = regexp.MustCompile(`^\w[\w.+-]*$`) // and not a path, which man would read
	// Bold and underlined text, as terminals and as printers have it.
	styling = regexp.MustCompile("\x1b\\[[0-9;]*m|.\x08")
	hyphens = strings.NewReplacer("\u2010", "-", "\u2212", "-")
)

// read reads a command's page.
func (m *Manual) read(name string) page {
	if name == m.last.name {
		return m.last
	}
	if !pageName.MatchString(name) {
		return page{}
	}
	for _, section := range []string{"1", "8"} { // commands, and the administrator's
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, "man", section, name)
		// Lines as long as paragraphs, neither justified nor hyphenated.
		cmd.Env = append(os.Environ(), "MANWIDTH=5000", "MANOPT=--nj --nh", "MANPAGER=cat", "PAGER=cat")
		out, err := cmd.Output()
		cancel()
		text := strings.TrimSpace(hyphens.Replace(styling.ReplaceAllString(string(out), "")))
		// A system without its pages may have a man that says so.
		if title, _, _ := strings.Cut(text, "\n"); err != nil || !strings.Contains(title, "("+section) {
			continue
		}
		m.last = page{name, section, strings.Split(text, "\n")}
		return m.last
	}
	return page{}
}

func (p page) entry(of, text string) (Entry, bool) {
	return Entry{Of: of, Text: text, Page: p.name + "(" + p.section + ")"}, text != ""
}

// summary is what the page says the command is: in a line, under its first
// heading, and at more length where it begins to describe it.
func (p page) summary() (Entry, bool) {
	var said []string
	heading, headings := "", 0
	for _, l := range p.lines[min(1, len(p.lines)):] {
		switch {
		case blank(l):
		case indent(l) == 0:
			heading, headings = strings.TrimSpace(l), headings+1
		case headings == 1:
			for _, dash := range []string{" - ", " -- ", " \u2013 ", " \u2014 "} {
				if _, what, ok := strings.Cut(l, dash); ok {
					l = what
					break
				}
			}
			said = append(said, strings.TrimSpace(l))
			headings++ // that's all of it
		case heading == "DESCRIPTION":
			said = append(said, strings.TrimSpace(l))
			return p.entry(p.name, strings.Join(said, "\n\n"))
		}
	}
	return p.entry(p.name, strings.Join(said, "\n\n"))
}

// optionTyped is what the page says of an option as typed: with a value, or
// several of one letter together, of which it's the last, as in completion.
func (p page) optionTyped(typed string) (Entry, bool) {
	name, _, _ := strings.Cut(typed, "=")
	if e, ok := p.option(name); ok || strings.HasPrefix(name, "--") || name == "-" {
		return e, ok
	}
	return p.option("-" + name[len(name)-1:])
}

// option is what the page says of an option: from the line that starts with it,
// all that's further in. If it's there more than once, as in a list of them
// all, the longest.
func (p page) option(name string) (Entry, bool) {
	var of, text string
	for i, l := range p.lines {
		if t, _ := tags(l); !named(t, name) {
			continue
		}
		if o, t := explained(p.lines[i:]); len(t) > len(text) {
			of, text = o, t
		}
	}
	return p.entry(of, text)
}

// explained is the entry that lines start with: its tags, on several lines if
// they share what's said of them, and that.
func explained(lines []string) (of, text string) {
	in := indent(lines[0])
	var heads, body []string
	for _, l := range lines {
		t, rest := tags(l)
		switch {
		case blank(l) || indent(l) > in:
			body = append(body, l)
		case t != "" && indent(l) == in && allBlank(body):
			heads = append(heads, t)
			body = []string{rest}
		default:
			return strings.Join(heads, "\n"), outdent(body)
		}
	}
	return strings.Join(heads, "\n"), outdent(body)
}

var gap = regexp.MustCompile(` {2,}`)

// tags splits a line that starts with options, "-a, --all  Show all", in those
// and what's said of them there, if anything; "" for another.
func tags(l string) (tags, rest string) {
	l = strings.TrimSpace(l)
	if !strings.HasPrefix(l, "-") {
		return "", ""
	}
	if at := gap.FindStringIndex(l); at != nil {
		return l[:at[0]], l[at[1]:]
	}
	return l, ""
}

var between = regexp.MustCompile(`,\s*|\s+/\s+|\s+or\s+`)

// named reports whether an option is one of the tags: "-n, --[no-]name=<value>".
func named(tags, option string) bool {
	for _, t := range between.Split(tags, -1) {
		on, either := strings.CutPrefix(t, "--[no-]")
		if either {
			t = "--" + on
		}
		if end := strings.IndexAny(t, " =[<:"); end >= 0 {
			t = t[:end]
		}
		if t == option || either && "--no-"+t[2:] == option {
			return true
		}
	}
	return false
}

func blank(l string) bool { return strings.TrimSpace(l) == "" }

func allBlank(lines []string) bool { return blank(strings.Join(lines, "")) }

func indent(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// outdent joins lines, less the space that all of them start with.
func outdent(lines []string) string {
	in := -1
	for _, l := range lines {
		if !blank(l) && (in < 0 || indent(l) < in) {
			in = indent(l)
		}
	}
	for i, l := range lines {
		lines[i] = l[min(len(l), max(in, 0)):]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
