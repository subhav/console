package session

import (
	"strings"
	"testing"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

func TestFooter(t *testing.T) {
	const (
		// As apt does it, going back to the cursor it saved, on 10 rows.
		apt    = "start\n\n\x1b7\x1b[0;9r\x1b8\x1b[1A"
		aptEnd = "\n\x1b7\x1b[0;10r\x1b8\x1b[1A\x1b[J"
		// As Enlighten does, going back to the last row that scrolls.
		enlighten    = "start\n\x1b[1;9r\x1b[9;1H"
		enlightenEnd = "\x1b[1;10r\x1b[11;1H\r\n"
	)
	apts := func(bar string) string { return "\x1b7\x1b[10;0f" + bar + "\x1b8" }
	enlightens := func(bar string) string { return "\x1b[10;1H\r\x1b[K" + bar + "\x1b[9;1H" }
	exit := shell.Exit{ID: 1}

	for _, test := range []struct {
		name   string
		events []shell.Event
		footer string // the last sent
		text   string // of the cells at the end
	}{
		{"drawn again, with output between", []shell.Event{
			out("stdout", apt+apts("10%")+"one\n"+apts("20%")+"two\n"+apts("30%")),
		}, "30%", "start|one|two"},
		{"erased as it's given back", []shell.Event{
			out("stdout", apt+apts("10%")+"one\n"+apts("20%")+aptEnd+"after\n"), exit,
		}, "", "start|one|after"},
		{"left as it's given back", []shell.Event{
			out("stdout", enlighten+enlightens("10%")+"one\n"+enlightens("100%")+enlightenEnd+"after\n"), exit,
		}, "", "start|one||100%|after"},
		{"of two rows", []shell.Event{
			out("stdout", "\x1b[1;8r\x1b[9;1Ha 1\x1b[10;1Hb 1\x1b[9;1Ha 2\n\x1b[10;3H2\n\x1b[8;1Hone\n"),
		}, "a 2|b 2", "one"},
		{"other streams go above it", []shell.Event{
			out("stdout", enlighten+enlightens("10%")), out("stderr", "oops\n"), out("stdout", "one\n"+enlightens("20%")),
		}, "20%", "start|oops|one"},
		{"gone if the program ends without giving it back", []shell.Event{
			out("stdout", apt+apts("10%")+"one\n"), exit,
		}, "", "start|one"},
		{"a region of the whole screen has none", []shell.Event{
			out("stdout", "\x1b[1;10rone\n\x1b[rtwo\n"),
		}, "", "one|two"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, sent := testSession(10)
			s.events(test.events...)
			footer := ""
			for _, u := range *sent {
				if u, ok := u.(protocol.Footer); ok {
					footer = texts(u.Content)
				}
			}
			if footer != test.footer {
				t.Errorf("footer %q, want %q", footer, test.footer)
			}
			var cells []string
			for _, c := range s.command(1).cells {
				if ls := c.final.Lines(0, c.final.Len()); len(ls) > 0 {
					cells = append(cells, texts(ls))
				}
				if c.r != nil && len(c.r.Live()) > 0 {
					cells = append(cells, texts(c.r.Live()))
				}
			}
			if got := strings.Join(cells, "|"); got != test.text {
				t.Errorf("got %q, want %q", got, test.text)
			}
		})
	}
}
