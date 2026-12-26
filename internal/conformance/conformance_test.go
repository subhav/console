// Package conformance runs other terminals' tests on how output is parsed
// (package vt) and rendered as lines (package lines). It isn't meant to pass
// them all, as it isn't a terminal: notes/terminal-support.md says which it
// doesn't, and why, and the tests hold it to that.
package conformance

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/vt"
)

// result is how a suite's case went.
type result struct{ name, got, want string }

// check compares results with the notes: a section headed as the suite, which
// counts the cases that are the same, and names the others, in backquotes, in
// the first column of a table.
func check(t *testing.T, suite string, results []result) {
	t.Helper()
	notes, err := os.ReadFile("../../notes/terminal-support.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(notes), "\n"+suite+"\n---")
	if !ok {
		t.Fatalf("the notes have no section %q", suite)
	}
	section, _, _ = strings.Cut(section, "\n---") // the next one's
	noted := map[string]bool{}
	for _, row := range regexp.MustCompile(`(?m)^\| ([^|]*) \|`).FindAllStringSubmatch(section, -1) {
		for _, name := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(row[1], -1) {
			noted[name[1]] = true
		}
	}
	same := 0
	for _, r := range results {
		if r.got == r.want {
			same++
			if noted[r.name] {
				t.Errorf("`%s` is the same now, but the notes say it isn't", r.name)
			}
		} else if !noted[r.name] {
			t.Errorf("`%s` is different, which the notes don't say:\n got %q\nwant %q", r.name, r.got, r.want)
		}
		delete(noted, r.name)
	}
	for name := range noted {
		t.Errorf("the notes have a case there isn't: `%s`", name)
	}
	if count := fmt.Sprintf("%d of %d", same, len(results)); !strings.Contains(section, count) {
		t.Errorf("%s are the same, which the notes don't say", count)
	}
}

// parse passes each thing sc finds in out to found.
func parse(sc *vt.Scanner, out []byte, found func(vt.Found, []byte)) {
	for len(out) > 0 {
		n, f := sc.Next(out)
		found(f, out[:n])
		out = out[n:]
	}
}

// screen is a renderer with the parser it's fed by.
type screen struct {
	*lines.Renderer
	sc vt.Scanner
}

func (s *screen) write(out []byte) {
	parse(&s.sc, out, func(f vt.Found, p []byte) { s.Render(f, p, &s.sc.Seq) })
}

// all is every line, final or not, to the one the cursor is on.
func (s *screen) all() []lines.Line {
	f, live := s.Final(), s.Live()
	for row, _ := s.Cursor(); len(live) <= row; {
		live = append(live, nil)
	}
	return append(f.Lines(f.Base(), f.Len()), live...)
}

// xterm.js's inputs, and the text xterm shows for them, 80 columns by 25 rows.
func TestXtermJS(t *testing.T) {
	inputs, _ := filepath.Glob("testdata/xterm.js/*.in")
	var results []result
	for _, input := range inputs {
		in, err := os.ReadFile(input)
		if err != nil {
			t.Fatal(err)
		}
		base := strings.TrimSuffix(input, ".in")
		want, err := os.ReadFile(base + ".text")
		if err != nil {
			t.Fatal(err)
		}
		s := screen{Renderer: lines.NewRenderer(25)}
		s.write(in)
		// The page wraps lines, as wide as it is.
		var rows []string
		for _, l := range s.all() {
			row := []rune(l.Text())
			for len(row) > 80 {
				rows = append(rows, string(row[:80]))
				row = row[80:]
			}
			rows = append(rows, string(row))
		}
		rows = rows[max(0, len(rows)-25):]
		results = append(results, result{filepath.Base(base), trim(rows), trim(strings.Split(string(want), "\n"))})
	}
	check(t, "Rendering: xterm.js", results)
}

// trim is rows without the blanks at their ends, or blank rows at the end.
func trim(rows []string) string {
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n")
}

// A libvterm test case: a name, and its lines, each a command with input for
// the terminal, or what's expected of it.
type vtermCase struct {
	name  string
	lines []vtermLine
}

type vtermLine struct{ word, rest string }

func libvterm(t *testing.T, file string) []vtermCase {
	t.Helper()
	data, err := os.ReadFile("testdata/libvterm/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var cases []vtermCase
	seen := map[string]int{}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, "!"); ok {
			if seen[name]++; seen[name] > 1 {
				name = fmt.Sprintf("%s (%d)", name, seen[name])
			}
			cases = append(cases, vtermCase{name: name})
		} else if word, rest, _ := strings.Cut(line, " "); len(cases) > 0 && word != "" && word != "#" {
			c := &cases[len(cases)-1]
			c.lines = append(c.lines, vtermLine{word, rest})
		}
	}
	return cases
}

// unquote is what a string in libvterm's tests is: Perl's, and perhaps
// repeated ("a" x 100).
func unquote(t *testing.T, s string) string {
	t.Helper()
	end := strings.LastIndexByte(s, '"') + 1
	s, times := s[:end], strings.TrimPrefix(s[end:], " x ")
	s = regexp.MustCompile(`\\x\{(..)\}`).ReplaceAllString(s, `\x$1`)
	out, err := strconv.Unquote(strings.ReplaceAll(s, `\e`, `\x1b`))
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	if times != "" {
		n, _ := strconv.Atoi(times)
		out = strings.Repeat(out, n)
	}
	return out
}

// number is one in C's syntax.
func number(s string) int {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 0, 0)
	return int(n)
}

// What libvterm's parser finds, against the scanner.
func TestLibvtermParser(t *testing.T) {
	var results []result
	for _, c := range libvterm(t, "02parser.test") {
		var got, want events
		var sc vt.Scanner
		data := "" // of a string, which may come in parts
		for _, l := range c.lines {
			switch l.word {
			case "PUSH":
				parse(&sc, []byte(unquote(t, l.rest)), func(f vt.Found, p []byte) { got.add(f, p, &sc.Seq) })
			case "text":
				for _, b := range strings.Split(l.rest, ",") {
					want.text(string([]byte{byte(number(b))}))
				}
			case "control":
				want.control(number(l.rest))
			case "escape":
				want.event("escape %s", unquote(t, l.rest))
			case "csi":
				want.event("csi %s", vtermCSI(l.rest))
			case "osc", "dcs", "apc", "pm", "sos":
				// ["the first part", and "the last"], after an OSC's number.
				rest, first := strings.CutPrefix(l.rest, "[")
				if first {
					data = ""
				}
				rest, last := strings.CutSuffix(rest, "]")
				if i := strings.IndexByte(rest, '"'); i >= 0 {
					if number := strings.TrimSpace(rest[:i]); number != "" {
						data = number + ";"
					}
					rest = unquote(t, rest[i:])
				}
				data += strings.TrimSpace(rest)
				if last && l.word == "osc" {
					want.event("osc %s", data)
				} else if last {
					want.event("string")
				}
			default:
				t.Fatalf("%s: %q", c.name, l)
			}
		}
		results = append(results, result{c.name, got.String(), want.String()})
	}
	check(t, "Parsing: libvterm", results)
}

// vtermCSI is a CSI sequence in libvterm's words, final byte first, then
// L=<private byte>, parameters (one with parts has a + after each but its
// last) and I=<intermediate byte>, in ours.
func vtermCSI(s string) string {
	words := strings.Fields(s)
	var private, params, intermediates string
	for _, w := range words[1:] {
		switch {
		case strings.HasPrefix(w, "L="):
			private = string(rune(number("0x" + w[2:])))
		case strings.HasPrefix(w, "I="):
			intermediates = string(rune(number("0x" + w[2:])))
		case w != "*": // none
			params = strings.NewReplacer("+,", ":", ",", ";", "*", "").Replace(w)
		}
	}
	return private + params + intermediates + string(rune(number(words[0])))
}

// events is what was found in output, written so as to be compared.
type events struct{ strings.Builder }

func (e *events) event(format string, args ...any) {
	fmt.Fprintf(e, "<"+format+">", args...)
}

func (e *events) text(s string) { e.WriteString(s) }
func (e *events) control(c int) { e.event("control %#x", c) }

func (e *events) add(f vt.Found, p []byte, seq *vt.Sequence) {
	switch f {
	case vt.Text:
		e.text(string(p))
	case vt.Control:
		e.control(int(p[len(p)-1]))
	case vt.Seq:
		switch seq.Kind {
		case vt.ESC:
			if len(seq.Intermediates) == 0 && seq.Final >= '@' && seq.Final <= '_' {
				e.control(int(seq.Final) + 0x40) // a C1 control, in 7 bits
			} else {
				e.event("escape %s%c", seq.Intermediates, seq.Final)
			}
		case vt.CSI:
			private := ""
			if seq.Private != 0 {
				private = string(rune(seq.Private))
			}
			params := regexp.MustCompile(`\b0+(\d)`).ReplaceAllString(string(seq.Params), "$1")
			e.event("csi %s%s%s%c", private, params, seq.Intermediates, seq.Final)
		case vt.OSC:
			e.event("osc %s", seq.Data)
		case vt.DCS:
			e.event("string")
		}
	}
}

// What libvterm decodes UTF-8 as, against text rendered.
func TestLibvtermUTF8(t *testing.T) {
	var results []result
	for _, c := range libvterm(t, "03encoding_utf8.test") {
		s := screen{Renderer: lines.NewRenderer(1)}
		var want strings.Builder
		for _, l := range c.lines {
			switch l.word {
			case "ENCIN":
				s.write([]byte(unquote(t, l.rest)))
			case "encout":
				for _, r := range strings.Split(l.rest, ",") {
					want.WriteRune(rune(number(r)))
				}
			default:
				t.Fatalf("%s: %q", c.name, l)
			}
		}
		results = append(results, result{c.name, s.all()[0].Text(), want.String()})
	}
	check(t, "Text: libvterm", results)
}

// The style libvterm has text in, against text rendered.
func TestLibvtermPen(t *testing.T) {
	onOff := map[bool]string{true: "on", false: "off"}
	color := func(c string) string {
		var r, g, b int
		if n, _ := fmt.Sscanf(c, "#%02x%02x%02x", &r, &g, &b); n == 3 {
			return fmt.Sprintf("rgb(%d,%d,%d)", r, g, b)
		} else if c != "" {
			return "idx(" + c + ")"
		}
		return "default"
	}
	var results []result
	s := screen{Renderer: lines.NewRenderer(1)}
	for _, c := range libvterm(t, "30state_pen.test") {
		var got, want strings.Builder
		var style lines.Style
		for _, l := range c.lines {
			switch l.word {
			case "PUSH":
				s.write([]byte("\r" + unquote(t, l.rest) + "x"))
				style = lines.Style{}
				if x := s.all()[0][0]; x.Style != nil {
					style = *x.Style
				}
			case "?pen":
				attr, value, _ := strings.Cut(l.rest, " = ")
				if strings.Contains(value, "is_default") {
					value = "default"
				}
				ours := "unknown"
				switch attr {
				case "bold":
					ours = onOff[style.Bold]
				case "italic":
					ours = onOff[style.Italic]
				case "reverse":
					ours = onOff[style.Inverse]
				case "underline": // only that it is
					ours, value = onOff[style.Underline], onOff[value != "0"]
				case "foreground":
					ours = color(style.Fg)
				case "background":
					ours = color(style.Bg)
				}
				fmt.Fprintf(&got, "%s %s\n", attr, ours)
				fmt.Fprintf(&want, "%s %s\n", attr, value)
			default:
				t.Fatalf("%s: %q", c.name, l)
			}
		}
		results = append(results, result{c.name, got.String(), want.String()})
	}
	check(t, "Style: libvterm", results)
}
