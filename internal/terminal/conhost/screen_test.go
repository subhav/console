package conhost

import "testing"

func TestScreen(t *testing.T) {
	write := func(text string) func(*screen) { return func(s *screen) { s.write([]byte(text), true) } }
	for _, tt := range []struct {
		name     string
		do       []func(*screen)
		out      string
		row, col int
	}{
		{"lines", []func(*screen){write("a\nb\r\nc\r"), write("\n")}, "a\r\nb\r\nc\r\n", 4, 1},
		{"line feeds alone", []func(*screen){func(s *screen) { s.write([]byte("ab\nc"), false) }}, "ab\nc", 2, 4},
		{"past the last line", []func(*screen){write("1\n2\n3\n4\n5\n6")}, "1\r\n2\r\n3\r\n4\r\n5\r\n6", 5, 2},
		{"counting down in place", []func(*screen){
			write("wait 2"), func(s *screen) { s.place(5, 0) }, write("1"),
		}, "wait 2\x1b[6G1", 1, 7},
		{"colors", []func(*screen){
			func(s *screen) { s.attributes = 0x4a }, write("x"), func(s *screen) { s.attributes = plain }, write("y"),
		}, "\x1b[0;92;41mx\x1b[0my", 1, 3},
		{"a color that nothing has", []func(*screen){func(s *screen) { s.attributes = 4; s.attributes = plain }, write("y")}, "y", 1, 2},
		{"all cleared", []func(*screen){write("a\nb"), func(s *screen) { s.fill(0, 0, 50, ' ') }}, "a\r\nb\x1b[H\x1b[2J\x1b[3J", 1, 1},
		{"the rest of a line cleared", []func(*screen){write("abc"), func(s *screen) { s.fill(1, 0, 9, ' ') }}, "abc\x1b[2G\x1b[K\x1b[4G", 1, 4},
		{"drawn elsewhere", []func(*screen){write("a\nb"), func(s *screen) { s.draw(2, 0, "xy") }}, "a\r\nb\x1b[1A\x1b[3Gxy\x1b[1B\x1b[2G", 2, 2},
		{"drawn past a row", []func(*screen){func(s *screen) { s.draw(5, 0, "0123456789") }}, "", 1, 1},
		{"what's typed", []func(*screen){func(s *screen) { s.Expect("Ann\r") }, write("Name: Ann\r\nhi Ann\n")}, "Name: hi Ann\r\n", 3, 1},
		{"typed ahead", []func(*screen){func(s *screen) { s.Expect("a\rb\r") }, write("1: a\n2: b\nab")}, "1: 2: ab", 3, 3},
		{"what only begins as what's typed", []func(*screen){func(s *screen) { s.Expect("An\r") }, write("An apple\nAn\n!")}, "An apple\r\n!", 3, 2},
		{"another screen", []func(*screen){func(s *screen) { s.another(true); s.place(2, 1); s.another(false); s.another(false) }},
			"\x1b[?1049h\x1b[2;3H\x1b[?1049l", 1, 1},
	} {
		s := newScreen(10, 5)
		for _, do := range tt.do {
			do(&s)
		}
		if string(s.out) != tt.out || s.Row != tt.row || s.Col != tt.col {
			t.Errorf("%s: %q, at %d,%d; want %q at %d,%d", tt.name, s.out, s.Row, s.Col, tt.out, tt.row, tt.col)
		}
	}
}
