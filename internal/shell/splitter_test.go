package shell

import (
	"fmt"
	"strings"
	"testing"
)

type chunk struct {
	id   int
	data string
}

func split(t *testing.T, writes ...string) ([]chunk, []int) {
	t.Helper()
	var chunks []chunk
	var done []int
	s := newSplitter("n0nce", func(id int, data []byte) {
		// Merge adjacent chunks for the same ID so tests don't depend on
		// where reads happened to break.
		if l := len(chunks); l > 0 && chunks[l-1].id == id {
			chunks[l-1].data += string(data)
			return
		}
		chunks = append(chunks, chunk{id, string(data)})
	}, func(id int) { done = append(done, id) })
	for _, w := range writes {
		s.Write([]byte(w))
	}
	return chunks, done
}

func mark(kind string, id int) string {
	return fmt.Sprintf("\x1b]6973;%s;n0nce;%d\a", kind, id)
}

func TestSplitterAttributesOutput(t *testing.T) {
	in := "motd\r\n" + mark("start", 1) + "hello\r\n" + mark("done", 1) + "[1]+ Done\r\n"
	chunks, done := split(t, in)
	want := []chunk{{0, "motd\r\n"}, {1, "hello\r\n"}, {0, "[1]+ Done\r\n"}}
	if fmt.Sprint(chunks) != fmt.Sprint(want) || fmt.Sprint(done) != "[1]" {
		t.Errorf("got %+v done %v, want %+v done [1]", chunks, done, want)
	}
}

func TestSplitterMarkerSplitAcrossWrites(t *testing.T) {
	in := mark("start", 7) + "out" + mark("done", 7)
	for i := 1; i < len(in); i++ {
		chunks, done := split(t, in[:i], in[i:])
		if fmt.Sprint(chunks) != fmt.Sprint([]chunk{{7, "out"}}) || fmt.Sprint(done) != "[7]" {
			t.Fatalf("split at %d: got %+v done %v", i, chunks, done)
		}
	}
}

func TestSplitterUTF8SplitAcrossWrites(t *testing.T) {
	in := "héllo → 世界"
	for i := 1; i < len(in); i++ {
		var got []string
		s := newSplitter("n0nce", func(_ int, d []byte) { got = append(got, string(d)) }, func(int) {})
		s.Write([]byte(in[:i]))
		s.Write([]byte(in[i:]))
		if strings.Join(got, "") != in {
			t.Fatalf("split at %d: %q", i, got)
		}
		for _, g := range got {
			if !strings.ContainsRune(g, '�') && !isValid(g) {
				t.Fatalf("split at %d: chunk %q is not valid UTF-8", i, g)
			}
		}
	}
}

func isValid(s string) bool { return strings.ToValidUTF8(s, "�") == s }

func TestSplitterIgnoresForeignMarkers(t *testing.T) {
	other := "\x1b]6973;done;wrong;1\a"
	osc := "\x1b]0;title\a"
	chunks, done := split(t, mark("start", 2)+other+osc+"x"+mark("done", 2))
	if fmt.Sprint(chunks) != fmt.Sprint([]chunk{{2, other + osc + "x"}}) || len(done) != 1 {
		t.Errorf("got %+v done %v", chunks, done)
	}
}

func TestSplitterUnterminatedLookalike(t *testing.T) {
	long := "\x1b]6973;" + strings.Repeat("x", 200)
	chunks, _ := split(t, long)
	if len(chunks) != 1 || chunks[0].data != long {
		t.Errorf("got %+v", chunks)
	}
}

func TestSplitterAltScreen(t *testing.T) {
	var log []string
	s := newSplitter("n0nce",
		func(id int, d []byte) { log = append(log, fmt.Sprintf("%d:%q", id, d)) },
		func(id int) { log = append(log, fmt.Sprintf("done %d", id)) })
	s.screen = func(id int, on bool) { log = append(log, fmt.Sprintf("screen %d %v", id, on)) }
	s.Write([]byte(mark("start", 3) + "a\x1b[?1049hb\x1b[?1049lc" + mark("done", 3)))
	want := []string{`3:"a\x1b[?1049h"`, "screen 3 true", `3:"b\x1b[?1049l"`, "screen 3 false", `3:"c"`, "done 3"}
	if fmt.Sprint(log) != fmt.Sprint(want) {
		t.Errorf("got  %q\nwant %q", log, want)
	}
}

// top takes the main screen, till it gives the arrow keys back. What only
// clears it doesn't, whatever it has set.
func TestSplitterMainScreen(t *testing.T) {
	var log []string
	s := newSplitter("n0nce", func(int, []byte) {}, func(int) {})
	s.screen = func(id int, on bool) { log = append(log, fmt.Sprint(id, on)) }
	const top, quit, clear = "\x1b[?1h\x1b=\x1b[?25l\x1b[H\x1b[2J", "\x1b[?1l\x1b>\x1b[25;1H\x1b[?25h", "\x1b[H\x1b[2J"
	for _, c := range []struct {
		name, out string
		want      []string
	}{
		{"top", top + "a\x1b[Hb" + quit, []string{"1 true", "1 false"}},
		{"twice, in a shell", clear + top + quit + "\x1b[?2004h$ " + clear + top + quit, []string{"1 true", "1 false", "1 true", "1 false"}},
		{"its help, which shows the cursor", top + "\x1b[?25h" + clear + "help\x1b[?25l" + clear + quit, []string{"1 true", "1 false"}},
		{"killed", top, []string{"1 true"}},
		{"clear", clear + "\x1b[3J", nil},
		{"clear, the cursor hidden", "\x1b[?25l" + clear + "\x1b[?25h", nil},
		{"python's or less -X's", "\x1b[?1h" + clear + "\x1b[?25l\x1b[1;1H>>> \x1b[?25h", nil},
		{"nano", "\x1b[?1049h" + top + "\x1b[?1049l\x1b[?1l", []string{"1 true", "1 false"}},
	} {
		log = nil
		s.Write([]byte(mark("start", 1) + c.out + mark("done", 1)))
		if fmt.Sprint(log) != fmt.Sprint(c.want) {
			t.Errorf("%s: got %q, want %q", c.name, log, c.want)
		}
	}
}

// Key modes are followed across reads, reported where they change, and
// each command starts without them; the shell's own, between commands,
// aren't reported.
func TestSplitterKeys(t *testing.T) {
	var log []string
	s := newSplitter("n0nce",
		func(id int, d []byte) { log = append(log, fmt.Sprintf("%d:%q", id, d)) },
		func(id int) { log = append(log, fmt.Sprintf("done %d", id)) })
	s.keys = func(id int, k KeyModes) { log = append(log, fmt.Sprintf("keys %d %+v", id, k)) }
	s.Write([]byte("\x1b[?2004h" + mark("start", 4) + "a\x1b[?1;20"))
	s.Write([]byte("04hb\x1b[?1lc\x1b[?1l" + mark("done", 4) + mark("start", 5) + "d" + mark("done", 5)))
	want := []string{
		`0:"\x1b[?2004h"`,
		`4:"a"`, `4:"\x1b[?1;2004h"`, "keys 4 {AppCursor:true BracketedPaste:true}",
		`4:"b\x1b[?1l"`, "keys 4 {AppCursor:false BracketedPaste:true}",
		`4:"c\x1b[?1l"`, "done 4",
		`5:"d"`, "done 5",
	}
	if fmt.Sprint(log) != fmt.Sprint(want) {
		t.Errorf("got  %q\nwant %q", log, want)
	}
}

func TestSplitterHoldsShortSequences(t *testing.T) {
	// A color sequence split across reads is never split across chunks.
	var got []string
	s := newSplitter("n0nce", func(_ int, d []byte) { got = append(got, string(d)) }, func(int) {})
	s.Write([]byte("x\x1b[3"))
	s.Write([]byte("1my"))
	if fmt.Sprint(got) != fmt.Sprint([]string{"x", "\x1b[31my"}) {
		t.Errorf("got %q", got)
	}
}

// The browser's marker, with a long URL, is recognized however the
// writes break it, and taken out of the output.
func TestSplitterOpenMarker(t *testing.T) {
	url := "https://example.com/?q=" + strings.Repeat("x", 3000)
	in := mark("start", 2) + "a" + "\x1b]6973;open;k3y;" + url + "\a" + "b" + mark("done", 2)
	for _, at := range []int{20, 40, 500, 2000, 3020} {
		var out string
		var opened []string
		s := newSplitter("n0nce", func(_ int, d []byte) { out += string(d) }, func(int) {})
		s.openKey = []byte("k3y")
		s.open = func(id int, u string) { opened = append(opened, fmt.Sprint(id, " ", u)) }
		s.Write([]byte(in[:at]))
		s.Write([]byte(in[at:]))
		if out != "ab" || len(opened) != 1 || opened[0] != "2 "+url {
			t.Fatalf("split at %d: output %.40q, opened %d", at, out, len(opened))
		}
	}
}
