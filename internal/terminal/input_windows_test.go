package terminal

import (
	"reflect"
	"testing"
)

func TestInputOf(t *testing.T) {
	lines := State{Lines: true, Echo: true}
	for _, tt := range []struct {
		name, typed string
		seen        sight
		want        Input
	}{
		{"keys", "a\n\x04", sight{}, Input{Text: "a\n\x04"}},
		{"lines", "a\nb\nc", sight{State: lines}, Input{Text: "a\rb\rc", Shown: "a\r\nb\r\nc", Lines: []string{"a", "b"}}},
		{"the end", "a\n\x04", sight{State: lines}, Input{Text: "a\r\x1a\r", Shown: "a\r\n", Lines: []string{"a"}}},
		{"the end, on a posix", "\x04", sight{State: lines, posix: true}, Input{Text: "\x04"}},
		{"a password", "secret\n", sight{State: State{Lines: true}}, Input{Text: "secret\r"}},
	} {
		if got := inputOf(tt.typed, tt.seen); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
