package wincon

import (
	"reflect"
	"testing"

	"github.com/raggedy/console/internal/terminal"
)

func TestInputOf(t *testing.T) {
	lines := terminal.State{Lines: true, Echo: true}
	for _, tt := range []struct {
		name, typed string
		seen        Sight
		want        terminal.Input
	}{
		{"keys", "a\n\x04", Sight{}, terminal.Input{Text: "a\n\x04"}},
		{"lines", "a\nb\nc", Sight{State: lines}, terminal.Input{Text: "a\rb\rc", Shown: "a\r\nb\r\nc", Lines: []string{"a", "b"}, Echoed: true}},
		{"the end", "a\n\x04", Sight{State: lines}, terminal.Input{Text: "a\r\x1a\r", Shown: "a\r\n", Lines: []string{"a"}, Echoed: true}},
		{"the end, on a posix", "\x04", Sight{State: lines, Posix: true}, terminal.Input{Text: "\x04", Echoed: true}},
		{"a password", "secret\n", Sight{State: terminal.State{Lines: true}}, terminal.Input{Text: "secret\r"}},
	} {
		if got := inputOf(tt.typed, tt.seen, true); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
