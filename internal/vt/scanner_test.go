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

// scan is the sequences in chunks.
func scan(chunks ...string) []seen {
	var s Scanner
	var out []seen
	for _, chunk := range chunks {
		for p := []byte(chunk); len(p) > 0; {
			n, found := s.Next(p)
			if q := s.Seq; found == Seq {
				out = append(out, seen{q.Kind, q.Start, q.End, q.Private, q.Final,
					string(q.Params), string(q.Intermediates), string(q.Data)})
			}
			p = p[n:]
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
		{"\x1b7\x1b(B", []seen{{kind: ESC, start: 0, end: 2, final: '7'}, {kind: ESC, start: 2, end: 5, final: 'B', inter: "("}}},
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
		"plain text":      "plain text",
		"a\r\nb\tc\x07":   "a\r\nb\tc\x07",
		"\x1b7saved\x1b8": "<1:7:>saved<1:8:>",
		"a\x7fb":          "a\x7fb",
		"é ✓":             "é ✓",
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
