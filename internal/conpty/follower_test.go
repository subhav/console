package conpty

import (
	"testing"

	"github.com/raggedy/console/internal/wincon"
)

func TestFollower(t *testing.T) {
	for _, tt := range []struct{ name, typed, in, out, answer string }{
		{"asked at the top", "", "\x1b[6n\x1b[1;1Hhi\r\n", "hi\r\n", "\x1b[1;1R"},
		{"asked partway along a line", "", "\r\nWaiting for 1\x1b[6n\x1b[2;14H seconds", "\r\nWaiting for 1 seconds", "\x1b[2;14R"},
		{"a place on the screen", "", "a\r\nb\x1b[1;3Hc", "a\r\nb\x1b[1A\x1b[3Gc", ""},
		{"rows drawn again", "", "ab\x1b7\x1b[1;1H\x1b[0;92mab        \x1b[2;1H\x1b[0;92m          \x1b8c\x1b[6n", "abc", "\x1b[1;4R"},
		{"a place saved, and gone back to", "", "ab\x1b7cd\x1b8e", "abcd\x1b[3Ge", ""},
		{"gone to, and not back", "", "ab\x1b7\x1b[3;1Hx\r\ny", "ab\x1b[2B\x1b[1G\ny", ""},
		{"a full line", "", "0123456789\x1b[6n\x1b[1;10H!", "0123456789!", "\x1b[1;10R"},
		{"past the last line", "", "1\n2\n3\n4\n5\n6\x1b[6n", "1\n2\n3\n4\n5\n6", "\x1b[5;2R"},
		{"wide characters", "", "世界\x1b[6n\x1b[1;5H", "世界", "\x1b[1;5R"},
		{"an echo", "Ann\r", "Name: \x1b[1;7HA\x1b[1;8H\x1b[1;8Hnn\r\nhi Ann\r\n", "Name: hi Ann\r\n", ""},
		{"an echo, later", "An\r", "An apple\r\nAn\r\n!", "An apple\r\n!", ""},
		{"lines typed ahead", "a\rb\r", "1: a\r\n2: b\r\nab", "1: 2: ab", ""},
		{"the alternate screen", "", "\x1b[?1049h\x1b[2;3Hx\x1b[?1049l\x1b[6n", "\x1b[?1049h\x1b[2;3Hx\x1b[?1049l", "\x1b[1;1R"},
		{"a marker", "", "\x1b]6973;start;n;1\a\x1b[6n", "\x1b]6973;start;n;1\a", "\x1b[1;1R"},
	} {
		// Whole, and a byte at a time.
		for _, size := range []int{len(tt.in), 1} {
			f := follower{Cursor: wincon.NewCursor(10, 5)}
			if tt.name == "asked partway along a line" {
				f.Cols = 40
			}
			f.Expect(tt.typed)
			var out, answer string
			for i := 0; i < len(tt.in); i += size {
				o, a := f.follow([]byte(tt.in[i : i+size]))
				out, answer = out+string(o), answer+a
			}
			if out != tt.out || answer != tt.answer {
				t.Errorf("%s, by %d: %q, answered %q; want %q and %q", tt.name, size, out, answer, tt.out, tt.answer)
			}
		}
	}
}
