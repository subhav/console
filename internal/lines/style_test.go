package lines

import "testing"

// Each changes the style the one before left.
func TestSGR(t *testing.T) {
	var s Style
	for _, c := range []struct {
		params string
		want   Style
	}{
		{"1;31", Style{Bold: true, Fg: "1"}},
		{"0", Style{}},
		{"92;104", Style{Fg: "10", Bg: "12"}},
		{"39", Style{Bg: "12"}},
		{"49", Style{}},
		{"38;5;208", Style{Fg: "208"}},
		{"48;2;255;0;16", Style{Fg: "208", Bg: "#ff0010"}},
		{"", Style{}},
		{"1;2;3;4;7;9", Style{Bold: true, Dim: true, Italic: true, Underline: true, Inverse: true, Strike: true}},
		{"22", Style{Italic: true, Underline: true, Inverse: true, Strike: true}},
		{"23;24", Style{Inverse: true, Strike: true}},
		{"27;29", Style{}},
		// In parts.
		{"1;4:3;31", Style{Bold: true, Underline: true, Fg: "1"}},
		{"4:0", Style{Bold: true, Fg: "1"}},
		{"0;38:2::1:2:3", Style{Fg: "#010203"}},
		{"38:5:9;48:2:4:5:6", Style{Fg: "9", Bg: "#040506"}},
		{"0;4;58;5;1", Style{Underline: true}}, // the underline's color isn't kept
		{"24;58:2::1:2:3", Style{}},
	} {
		s.sgr([]byte(c.params))
		if s != c.want {
			t.Errorf("%q: %+v, want %+v", c.params, s, c.want)
		}
	}
}
