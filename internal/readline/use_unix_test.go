//go:build unix

package readline

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestModes(t *testing.T) {
	const lflag = unix.ISIG | unix.IEXTEN
	for _, c := range []struct {
		name string
		tio  unix.Termios
		want bool
	}{
		{"readline", unix.Termios{Lflag: lflag, Oflag: unix.OPOST}, true},
		{"cooked", unix.Termios{Lflag: lflag | unix.ICANON | unix.ECHO, Iflag: unix.ICRNL, Oflag: unix.OPOST}, false},
		{"raw", unix.Termios{}, false},
		{"pyrepl", unix.Termios{Lflag: lflag, Iflag: unix.ICRNL}, false},
		{"cbreak", unix.Termios{Lflag: lflag, Iflag: unix.ICRNL, Oflag: unix.OPOST}, false},
		{"node", unix.Termios{Oflag: unix.OPOST}, false},
	} {
		if got := Modes(&c.tio); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
