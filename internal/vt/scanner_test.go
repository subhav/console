package vt

import (
	"fmt"
	"strings"
	"testing"
)

type seen struct {
	kind                Kind
	start, end          int64
	private, final      byte
	params, inter, data string
}

func scan(chunks ...string) []seen {
	var s Scanner
	var out []seen
	for _, chunk := range chunks {
		for i := 0; i < len(chunk); i++ {
			if s.Step(chunk[i]) {
				q := s.Seq
				out = append(out, seen{q.Kind, q.Start, q.End, q.Private, q.Final,
					string(q.Params), string(q.Intermediates), string(q.Data)})
			}
		}
	}
	return out
}

func TestSequences(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []seen
	}{
		{"plain text\r\n", nil},
		{"a\x1b[1;31mb", []seen{{kind: CSI, start: 1, end: 8, final: 'm', params: "1;31"}}},
		{"\x1b[38:2::1:2:3m", []seen{{kind: CSI, start: 0, end: 14, final: 'm', params: "38:2::1:2:3"}}},
		{"\x1b[?1049h", []seen{{kind: CSI, start: 0, end: 8, private: '?', final: 'h', params: "1049"}}},
		{"\x1b[ q", []seen{{kind: CSI, start: 0, end: 4, final: 'q', inter: " "}}},
		{"\x1b7\x1b(B", []seen{{kind: ESC, start: 0, end: 2, final: '7'}, {kind: ESC, start: 2, end: 5, final: 'B', inter: "("}}},
		{"\x1b]0;title\a", []seen{{kind: OSC, start: 0, end: 10, data: "0;title"}}},
		{"\x1b]8;;http://x\x1b\\", []seen{{kind: OSC, start: 0, end: 15, data: "8;;http://x"}}},
		{"\x1bPq#0;2\x1b\\", []seen{{kind: DCS, start: 0, end: 9}}},
		// Controls inside a sequence don't end it.
		{"\x1b[1\n2m", []seen{{kind: CSI, start: 0, end: 6, final: 'm', params: "12"}}},
		// CAN aborts; the next ESC starts over.
		{"\x1b[12\x18m\x1b[3m", []seen{{kind: CSI, start: 6, end: 10, final: 'm', params: "3"}}},
		// ESC inside a CSI restarts.
		{"\x1b[12\x1b[3m", []seen{{kind: CSI, start: 4, end: 8, final: 'm', params: "3"}}},
		// ESC inside an OSC that isn't ST abandons it and starts a new sequence.
		{"\x1b]0;t\x1b[2J", []seen{{kind: CSI, start: 5, end: 9, final: 'J', params: "2"}}},
		{"\x1b]0;t\x1b7", []seen{{kind: ESC, start: 5, end: 7, final: '7'}}},
		// Private marker after parameters is malformed: ignored to the final byte.
		{"\x1b[1?hx\x1b[m", []seen{{kind: CSI, start: 6, end: 9, final: 'm'}}},
		// UTF-8 is text, even bytes that are C1 controls in 8-bit encodings.
		{"é\u0090世\x1b[m", []seen{{kind: CSI, start: 7, end: 10, final: 'm'}}},
	} {
		got := scan(tc.in)
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%q:\n got %+v\nwant %+v", tc.in, got, tc.want)
		}
		// Splitting the input at any point gives the same result.
		for i := 1; i < len(tc.in); i++ {
			if split := scan(tc.in[:i], tc.in[i:]); fmt.Sprint(split) != fmt.Sprint(got) {
				t.Errorf("%q split at %d: %+v", tc.in, i, split)
			}
		}
	}
}

func TestPending(t *testing.T) {
	var s Scanner
	for _, c := range []byte("ab\x1b]0;ti") {
		s.Step(c)
	}
	if start, ok := s.Pending(); !ok || start != 2 {
		t.Errorf("Pending() = %d, %v", start, ok)
	}
	s.Step('\a')
	if _, ok := s.Pending(); ok {
		t.Error("still pending after BEL")
	}
}

func TestTruncation(t *testing.T) {
	long := strings.Repeat("x", 2*maxData)
	got := scan("\x1b]" + long + "\a")
	if len(got) != 1 || len(got[0].data) != maxData {
		t.Fatalf("got %d sequences, data %d bytes", len(got), len(got[0].data))
	}
}

func TestAltScreen(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[?1049h":   "on",
		"\x1b[?1049l":   "off",
		"\x1b[?47h":     "on",
		"\x1b[?1;1049h": "on",
		"\x1b[?25l":     "none", // hide cursor
		"\x1b[1049h":    "none", // not private
	} {
		var s Scanner
		got := "none"
		for i := 0; i < len(in); i++ {
			if s.Step(in[i]) {
				if on, ok := s.Seq.AltScreen(); ok {
					got = map[bool]string{true: "on", false: "off"}[on]
				}
			}
		}
		if got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

func TestParam(t *testing.T) {
	for in, want := range map[string][3]int{
		"\x1b[H":                        {7, 7, 7},
		"\x1b[0;12H":                    {7, 12, 7},
		"\x1b[;99999999999999999999;1H": {7, maxParam, 1},
	} {
		var s Scanner
		s.Next([]byte(in))
		if got := [3]int{s.Seq.Param(0, 7), s.Seq.Param(1, 7), s.Seq.Param(2, 7)}; got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func BenchmarkText(b *testing.B) {
	out := []byte(strings.Repeat("some ordinary output \x1b[32mok\x1b[0m\r\n", 1000))
	b.SetBytes(int64(len(out)))
	for i := 0; i < b.N; i++ {
		var s Scanner
		for _, c := range out {
			s.Step(c)
		}
	}
}

// next is what Next makes of chunks: text and controls as they are, and each
// sequence as <kind:final:data>.
func next(chunks ...string) string {
	var s Scanner
	var b strings.Builder
	for _, chunk := range chunks {
		for p := []byte(chunk); len(p) > 0; {
			n, found := s.Next(p)
			switch found {
			case Text:
				b.Write(p[:n])
			case Control:
				b.WriteByte(p[n-1])
			case Seq:
				fmt.Fprintf(&b, "<%d:%c:%s>", s.Seq.Kind, max(s.Seq.Final, '.'), s.Seq.Data)
			}
			p = p[n:]
		}
	}
	return b.String()
}

func TestNext(t *testing.T) {
	for in, want := range map[string]string{
		"plain text":                  "plain text",
		"a\r\nb\tc\x07":               "a\r\nb\tc\x07",
		"\x1b[1;31mred\x1b[0m":        "<2:m:>red<2:m:>",
		"\x1b]8;;http://x\x07link":    "<3:.:8;;http://x>link",
		"\x1b]0;title\x1b\\after":     "<3:.:0;title>after",
		"\x1b[1\n2m":                  "\n<2:m:>",   // a control inside a CSI is executed
		"\x1b]0;a\nb\x07":             "<3:.:0;ab>", // but not inside a string
		"\x1b[1\x18text":              "\x18text",   // CAN abandons the sequence
		"\x1b[1$:9mtext":              "text",       // malformed: ignored to its final byte
		"\x1b]0;no end\x1b[2Jcleared": "<2:J:>cleared",
		"\x1b7saved\x1b8":             "<1:7:>saved<1:8:>",
		"a\x7fb":                      "a\x7fb",
		"é ✓":                         "é ✓",
	} {
		if got := next(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
		// The same, however it's split.
		for i := 1; i < len(in); i++ {
			if got := next(in[:i], in[i:]); got != want {
				t.Errorf("%q split at %d: %q, want %q", in, i, got, want)
			}
		}
	}
}

func BenchmarkNext(b *testing.B) {
	out := []byte(strings.Repeat("some ordinary output \x1b[32mok\x1b[0m\r\n", 1000))
	b.SetBytes(int64(len(out)))
	for i := 0; i < b.N; i++ {
		var s Scanner
		for p := out; len(p) > 0; {
			n, _ := s.Next(p)
			p = p[n:]
		}
	}
}
