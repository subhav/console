package vt

import "testing"

// parse is the sequence that in is.
func parse(in string) *Sequence {
	var s Scanner
	s.Next([]byte(in))
	return &s.Seq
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
		got := "none"
		if on, ok := parse(in).AltScreen(); ok {
			got = map[bool]string{true: "on", false: "off"}[on]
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
		seq := parse(in)
		if got := [3]int{seq.Param(0, 7), seq.Param(1, 7), seq.Param(2, 7)}; got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func TestScreenAndCursor(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[2J":   "erases",
		"\x1b[J":    "",
		"\x1b7":     "saves",
		"\x1b[s":    "saves",
		"\x1b[1;5s": "", // margins
		"\x1b8":     "restores",
		"\x1b[u":    "restores",
		"\x1b#8":    "", // fills the screen with E
		"\x1b[?u":   "", // asks for the keyboard's mode
	} {
		got, seq := "", parse(in)
		if seq.ErasesScreen() {
			got += "erases"
		}
		if seq.SavesCursor() {
			got += "saves"
		}
		if seq.RestoresCursor() {
			got += "restores"
		}
		if got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
