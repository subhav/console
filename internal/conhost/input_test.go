package conhost

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
)

// american is some of that layout.
func american(c uint16) uint16 {
	switch {
	case c >= 'a' && c <= 'z':
		return c - 'a' + 'A'
	case c >= 'A' && c <= 'Z':
		return 1<<8 | c
	case c == '\r', c == 0x1b, c == ' ':
		return c
	case c < ' ':
		return 2<<8 | c + '@'
	}
	return 0xffff
}

func TestKeys(t *testing.T) {
	for _, tt := range []struct {
		typed     string
		sequences bool
		want      string // each key going down: the key, its character, what's held
	}{
		{"aB\r", false, "41:61:0 42:42:10 d:d:0"},
		{"\x04", false, "44:4:8"},
		{"é😀", false, "0:e9:0 0:d83d:0 0:de00:0"},
		{"\x7f", false, "8:8:0"},
		{"\x7f", true, "0:7f:0"},
		{"\x1b", false, "1b:1b:0"},
		{"\x1b[A\x1b[1;5C\x1b[3~", false, "26:0:100 27:0:108 2e:0:100"},
		{"\x1bx", false, "58:78:2"},
		{"\x1b[A", true, "1b:1b:0 0:5b:0 41:41:10"},
	} {
		var got []string
		up := 0
		for _, e := range layout(american).keys(tt.typed, tt.sequences) {
			if e[4] != 0 {
				got = append(got, fmt.Sprintf("%x:%x:%x", int(e[10])|int(e[11])<<8, e.char(), int(e[16])|int(e[17])<<8))
			} else if up++; up > len(got) {
				t.Errorf("%q: key %d goes up before it's down", tt.typed, up)
			}
		}
		if up != len(got) {
			t.Errorf("%q: %d keys go down, %d up", tt.typed, len(got), up)
		}
		if got := strings.Join(got, " "); got != tt.want {
			t.Errorf("%q: %s, want %s", tt.typed, got, tt.want)
		}
	}
}

func TestTake(t *testing.T) {
	encode := func(text []uint16) []byte { return []byte(string(utf16.Decode(text))) }
	in := input{events: layout(american).keys("bob\rann\rx", false)}
	for _, want := range []string{"bo", "b\r", "\n", "an", "n\r", "\n"} {
		if got, ok := in.take(2, true, false, encode); !ok || string(got) != want {
			t.Fatalf("took %q, want %q", got, want)
		}
	}
	if got, ok := in.take(2, true, false, encode); ok {
		t.Errorf("took %q, which is no line", got)
	}
	if got, ok := in.take(2, false, false, encode); !ok || string(got) != "x" {
		t.Errorf("took %q of keys", got)
	}
	in.events = layout(american).keys("bob\rann\r", false)
	in.take(1, true, false, encode)
	if got := in.clear(); got != "ob\nann\n" || len(in.events) != 1 {
		t.Errorf("cleared %q, and left %d", got, len(in.events))
	}
	if got := in.drop(); got != "" {
		t.Errorf("and then %q", got)
	}
}
