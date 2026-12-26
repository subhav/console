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
