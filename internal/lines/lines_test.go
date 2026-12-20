package lines

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/raggedy/console/internal/vt"
)

// feed renders p as the session does: parsed by sc, which carries on from
// the last write.
func feed(r *Renderer, sc *vt.Scanner, p []byte) {
	for len(p) > 0 {
		n, found := sc.Next(p)
		switch found {
		case vt.Text:
			r.Text(p[:n])
		case vt.Control:
			r.Control(p[n-1])
		case vt.Seq:
			r.Sequence(&sc.Seq)
		}
		p = p[n:]
	}
}

// write renders p, which ends with whole sequences.
func (r *Renderer) write(p []byte) { feed(r, new(vt.Scanner), p) }

// render is all of input's lines.
func render(input string) []Line {
	r := New(1 << 30)
	r.write([]byte(input))
	return append(final(r), r.Live()...)
}

// final is r's final lines, those kept.
func final(r *Renderer) []Line {
	f := r.Final()
	return f.Lines(f.Base(), f.Len())
}

func text(lines []Line) string {
	s := make([]string, len(lines))
	for i, l := range lines {
		s[i] = l.Text()
	}
	return strings.Join(s, "\n")
}

// The fixtures are shared with the client's tests (web/test/ansi.test.js).
func TestFixtures(t *testing.T) {
	data, err := os.ReadFile("testdata/render.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Name, Input string
		Lines       []Line
	}
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		if got := render(f.Input); !reflect.DeepEqual(got, f.Lines) {
			want, _ := json.Marshal(f.Lines)
			have, _ := json.Marshal(got)
			t.Errorf("%s:\n got %s\nwant %s", f.Name, have, want)
		}
	}
}

func TestWritesSplitAnywhere(t *testing.T) {
	input := "a\x1b[1;31mred\x1b[0m\r\n10%\r100%\x1b]0;t\x07\r\n世界 é\r\n\x1b]8;;https://a.test/\x1b\\x\x1b]8;;\x1b\\\x1b[1A\x1b[2Kx\r\n"
	whole := render(input)
	for i := 1; i < len(input); i++ {
		r, sc := New(1<<30), new(vt.Scanner)
		feed(r, sc, []byte(input[:i]))
		feed(r, sc, []byte(input[i:]))
		if got := append(final(r), r.Live()...); !reflect.DeepEqual(got, whole) {
			t.Errorf("split at %d: got %q, want %q", i, text(got), text(whole))
		}
	}
}

func TestFinalLines(t *testing.T) {
	r := New(3)
	r.write([]byte("1\r\n2\r\n3\r\n4\r\n5"))
	if got := text(final(r)); got != "1\n2" {
		t.Errorf("final: %q", got)
	}
	if got := text(r.Live()); got != "3\n4\n5" {
		t.Errorf("live: %q", got)
	}
	// The cursor can't move above the live lines, like a terminal's screen.
	r.write([]byte("\x1b[10A\rX"))
	if got := text(r.Live()); got != "X\n4\n5" {
		t.Errorf("after moving up: %q", got)
	}
	if row, col := r.Cursor(); row != 0 || col != 1 {
		t.Errorf("cursor: %d, %d", row, col)
	}
	// A trailing newline leaves the cursor on an empty line, left out.
	r.write([]byte("\x1b[2B\r\n"))
	if got, row := text(r.Live()), 0; got != "4\n5" {
		t.Errorf("after a newline: %q", got)
	} else if row, _ = r.Cursor(); row != 2 {
		t.Errorf("cursor row %d, want 2: past the last live line", row)
	}
}

func TestSplit(t *testing.T) {
	r := New(24)
	r.write([]byte("Reading lists\r\nDone\r\nContinue? [Y/n] "))
	rest := r.Split()
	if got := text(append(final(r), r.Live()...)); got != "Reading lists\nDone" {
		t.Errorf("before: %q", got)
	}
	rest.write([]byte("y\r\nok\r\n"))
	if got := text(append(final(rest), rest.Live()...)); got != "Continue? [Y/n] y\nok" {
		t.Errorf("after: %q", got)
	}
}

func TestClose(t *testing.T) {
	r := New(24)
	r.write([]byte("a\r\nName: "))
	if !r.AtPrompt() {
		t.Error("not at the prompt")
	}
	if lead := r.Close(true); lead.Text() != "Name: " {
		t.Errorf("lead %q", lead.Text())
	}
	if got := text(final(r)); got != "a" {
		t.Errorf("final %q", got)
	}
	r.write([]byte("b\r\nc\x1b[A"))
	if r.AtPrompt() {
		t.Error("at the prompt, on a line above the last")
	}
	if lead := r.Close(true); lead != nil {
		t.Errorf("lead %q", lead.Text())
	}
	if got := text(final(r)); got != "a\nb\nc" {
		t.Errorf("final %q", got)
	}
}

func TestBounded(t *testing.T) {
	r := New(24)
	r.write([]byte("\x1b[999999999Cx\x1b[999999999Gy"))
	if n := len([]rune(r.Live()[0].Text())); n > maxCol+1 {
		t.Errorf("a line of %d columns", n)
	}
}

func BenchmarkWrite(b *testing.B) {
	line := []byte("some output line \x1b[32mok\x1b[0m\r\n")
	r, sc := New(24), new(vt.Scanner)
	b.SetBytes(int64(len(line)))
	for i := 0; i < b.N; i++ {
		feed(r, sc, line)
		if i%100 == 0 {
			r.Final().Drop(100)
		}
	}
}

func TestStore(t *testing.T) {
	r := New(1)
	r.write([]byte("a\x1b[1mb\x1b[0m\r\n\r\n\x1b[1mc\x1b[0m\r\nd\r\n"))
	f := r.Final()
	want := render("a\x1b[1mb\x1b[0m\r\n\r\n\x1b[1mc\x1b[0m\r\nd")
	if got := f.Lines(0, 4); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", text(got), text(want))
	}
	if got := string(f.Text(0)); got != "ab" {
		t.Errorf("text %q", got)
	}
	f.Drop(2)
	if f.Base() != 2 || f.Len() != 4 {
		t.Errorf("base %d, len %d", f.Base(), f.Len())
	}
	if got := f.Lines(2, 4); !reflect.DeepEqual(got, want[2:]) {
		t.Errorf("after dropping: %q", text(got))
	}
	r.write([]byte("e\r\n"))
	if got := text(f.Lines(2, 5)); got != "c\nd\ne" {
		t.Errorf("after more: %q", got)
	}
}
