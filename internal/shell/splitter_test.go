package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// recording is what a splitter makes of what's written to it.
type recording struct {
	chunks []string // of output, as they came: "<id>:<data>"
	log    []string // these, joined where one command's come together, and the rest between
}

// record writes to a new splitter.
func record(writes ...string) *recording {
	r := &recording{}
	chunk := -1 // the command whose output is last in the log
	note := func(format string, args ...any) {
		r.log = append(r.log, fmt.Sprintf(format, args...))
		chunk = -1
	}
	s := newSplitter("n0nce", func(id int, data []byte) {
		r.chunks = append(r.chunks, fmt.Sprintf("%d:%s", id, data))
		if chunk == id {
			r.log[len(r.log)-1] += string(data)
			return
		}
		note("%d:%s", id, data)
		chunk = id
	}, func(id int) { note("done %d", id) })
	s.screen = func(id int, on bool) { note("screen %d %v", id, on) }
	s.keys = func(k Keys) { note("keys %+v", k) }
	s.openKey = []byte("k3y")
	s.open = func(id int, url string) { note("open %d %s", id, url) }
	for _, w := range writes {
		s.Write([]byte(w))
	}
	return r
}

func (r *recording) want(t *testing.T, log ...string) {
	t.Helper()
	if !slices.Equal(r.log, log) {
		t.Errorf("got  %.2000q\nwant %.2000q", r.log, log)
	}
}

func mark(kind string, id int) string {
	return fmt.Sprintf("\x1b]6973;%s;n0nce;%d\a", kind, id)
}

func TestSplitterAttributesOutput(t *testing.T) {
	record("motd\r\n"+mark("start", 1)+"hello\r\n"+mark("done", 1)+"[1]+ Done\r\n").
		want(t, "0:motd\r\n", "1:hello\r\n", "done 1", "0:[1]+ Done\r\n")
}

// Markers are recognized however the writes break them; the browser's, with a
// long URL, too.
func TestSplitterMarkerSplitAcrossWrites(t *testing.T) {
	url := "https://example.com/?q=" + strings.Repeat("x", 3000)
	in := mark("start", 7) + "a\x1b]6973;open;k3y;" + url + "\ab" + mark("done", 7)
	for i := 1; i < len(in); i++ {
		record(in[:i], in[i:]).want(t, "7:a", "open 7 "+url, "7:b", "done 7")
		if t.Failed() {
			t.Fatalf("split at %d", i)
		}
	}
}

func TestSplitterUTF8SplitAcrossWrites(t *testing.T) {
	in := "héllo → 世界"
	for i := 1; i < len(in); i++ {
		r := record(in[:i], in[i:])
		r.want(t, "0:"+in)
		for _, chunk := range r.chunks {
			if !utf8.ValidString(chunk) {
				t.Errorf("split at %d: %q is not valid UTF-8", i, chunk)
			}
		}
	}
}

// A color sequence split across reads is never split across chunks.
func TestSplitterHoldsShortSequences(t *testing.T) {
	if got, want := record("x\x1b[3", "1my").chunks, []string{"0:x", "0:\x1b[31my"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSplitterIgnoresForeignMarkers(t *testing.T) {
	const others = "\x1b]6973;done;wrong;1\a\x1b]6973;open;wrong;https://x\a\x1b]0;title\a"
	record(mark("start", 2)+others+"x"+mark("done", 2)).want(t, "2:"+others+"x", "done 2")
	unterminated := "\x1b]6973;" + strings.Repeat("x", 200)
	record(unterminated).want(t, "0:"+unterminated)
}

func TestSplitterAltScreen(t *testing.T) {
	record(mark("start", 3)+"a\x1b[?1049hb\x1b[?1049lc"+mark("done", 3)).
		want(t, "3:a\x1b[?1049h", "screen 3 true", "3:b\x1b[?1049l", "screen 3 false", "3:c", "done 3")
}

// top takes the main screen, till it gives the arrow keys back. What only
// clears it doesn't, whatever it has set.
func TestSplitterMainScreen(t *testing.T) {
	const top, quit, clear = "\x1b[?1h\x1b=\x1b[?25l\x1b[H\x1b[2J", "\x1b[?1l\x1b>\x1b[25;1H\x1b[?25h", "\x1b[H\x1b[2J"
	for _, c := range []struct {
		name, out string
		want      string
	}{
		{"top", top + "a\x1b[Hb" + quit, "true false"},
		{"twice, in a shell", clear + top + quit + "\x1b[?2004h$ " + clear + top + quit, "true false true false"},
		{"its help, which shows the cursor", top + "\x1b[?25h" + clear + "help\x1b[?25l" + clear + quit, "true false"},
		{"killed", top, "true"},
		{"clear", clear + "\x1b[3J", ""},
		{"clear, the cursor hidden", "\x1b[?25l" + clear + "\x1b[?25h", ""},
		{"python's or less -X's", "\x1b[?1h" + clear + "\x1b[?25l\x1b[1;1H>>> \x1b[?25h", ""},
		{"nano", "\x1b[?1049h" + top + "\x1b[?1049l\x1b[?1l", "true false"},
	} {
		var got []string
		for _, line := range record(mark("start", 1) + c.out + mark("done", 1)).log {
			if on, ok := strings.CutPrefix(line, "screen 1 "); ok {
				got = append(got, on)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// Key modes are followed across reads, reported where they change, and
// each command starts without them; the shell's own, between commands,
// aren't reported.
func TestSplitterKeys(t *testing.T) {
	record("\x1b[?2004h"+mark("start", 4)+"a\x1b[?1;20",
		"04hb\x1b[?1lc\x1b[?1l"+mark("done", 4)+mark("start", 5)+"d"+mark("done", 5)).want(t,
		"0:\x1b[?2004h",
		"4:a\x1b[?1;2004h", "keys {ID:4 AppCursor:true BracketedPaste:true}",
		"4:b\x1b[?1l", "keys {ID:4 AppCursor:false BracketedPaste:true}",
		"4:c\x1b[?1l", "done 4",
		"5:d", "done 5",
	)
}
