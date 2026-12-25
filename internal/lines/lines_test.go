package lines

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/raggedy/console/internal/vt"
)

// feed renders p as the session does: parsed by sc, which carries on from
// the last write.
func feed(r *Renderer, sc *vt.Scanner, p []byte) {
	for len(p) > 0 {
		n, found := sc.Next(p)
		r.Render(found, p[:n], &sc.Seq)
		p = p[n:]
	}
}

// write renders p, which ends with whole sequences.
func (r *Renderer) write(p []byte) { feed(r, new(vt.Scanner), p) }

// render is all of input's lines.
func render(input string) []Line {
	r := NewRenderer(1 << 30)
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
		r, sc := NewRenderer(1<<30), new(vt.Scanner)
		feed(r, sc, []byte(input[:i]))
		feed(r, sc, []byte(input[i:]))
		if got := append(final(r), r.Live()...); !reflect.DeepEqual(got, whole) {
			t.Errorf("split at %d: got %q, want %q", i, text(got), text(whole))
		}
	}
}

func TestFinalLines(t *testing.T) {
	r := NewRenderer(3)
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
	r := NewRenderer(24)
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
	r := NewRenderer(24)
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
	r := NewRenderer(24)
	r.write([]byte("\x1b[999999999Cx\x1b[999999999Gy"))
	if n := len([]rune(r.Live()[0].Text())); n != maxCol {
		t.Errorf("a line of %d columns", n)
	}
	r.write([]byte("\r\n\x1b[999999999B\x1b[999999999E"))
	if n := r.Final().Len() + len(r.Live()); n > 3*24 {
		t.Errorf("%d lines", n)
	}
}

// A line too long goes on in the next, and says so.
func TestContinues(t *testing.T) {
	r := NewRenderer(2)
	r.write([]byte("\x1b[1m" + strings.Repeat("é", 2*maxCol+1) + "\x1b[0m\r\n" + strings.Repeat("x", maxCol) + "\r\nend"))
	r.Close(false)
	var got []string
	for _, l := range r.Final().Lines(0, r.Final().Len()) {
		last := l[len(l)-1].Style
		got = append(got, fmt.Sprint(len([]rune(l.Text())), last != nil && last.Continues))
	}
	want := []string{fmt.Sprint(maxCol, true), fmt.Sprint(maxCol, true), "1 false", fmt.Sprint(maxCol, false), "3 false"}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// So does one of tabs.
func TestContinuesTabs(t *testing.T) {
	r := NewRenderer(24)
	r.write([]byte(strings.Repeat("\t", maxCol/8+1) + "x"))
	if live := r.Live(); len(live) != 2 || live[1].Text() != "        x" {
		t.Errorf("%d lines", len(live))
	}
}

// The cursor can be past the end of a line that isn't full.
func TestContinuesShortLine(t *testing.T) {
	full := strings.Repeat("x", maxCol)
	for _, in := range []string{full + "\x1b[2Ky", full + "\x1b[By"} {
		r := NewRenderer(24)
		r.write([]byte(in))
		if live := r.Live(); live[len(live)-1].Text() != "y" {
			t.Errorf("%.8q: %.40q", in[len(in)-8:], text(live))
		}
	}
}

// Lines are found whichever chunk they're in, and dropped with theirs.
func TestStoreChunks(t *testing.T) {
	r := NewRenderer(1)
	const n = 50_000
	for i := range n {
		r.write([]byte(fmt.Sprintf("line \x1b[1m%d\x1b[0m\r\n", i)))
	}
	f := r.Final()
	if len(f.chunks) < 10 {
		t.Fatalf("%d chunks", len(f.chunks))
	}
	all := f.Size()
	for _, from := range []int{0, 1, n / 2, n - 1} {
		f.Drop(from - f.Base())
		for _, i := range []int{from, (from + n) / 2, n - 1} {
			if got, want := f.Line(i).Text(), fmt.Sprintf("line %d", i); got != want || string(f.Text(i)) != want {
				t.Fatalf("line %d is %q", i, got)
			}
		}
		if got, most := f.Size(), all*(n-from)/n+2*chunkSize; got > most {
			t.Errorf("%d bytes from line %d on, more than %d", got, from, most)
		}
	}
	f.Drop(n)
	if f.Base() != n || f.Len() != n || f.Size() != 0 {
		t.Errorf("base %d, len %d, size %d", f.Base(), f.Len(), f.Size())
	}
}

func BenchmarkWrite(b *testing.B) {
	line := []byte("some output line \x1b[32mok\x1b[0m\r\n")
	r, sc := NewRenderer(24), new(vt.Scanner)
	b.SetBytes(int64(len(line)))
	for i := 0; i < b.N; i++ {
		feed(r, sc, line)
		if i%100 == 0 {
			r.Final().Drop(100)
		}
	}
}

func TestStore(t *testing.T) {
	r := NewRenderer(1)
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
