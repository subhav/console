package readline

import (
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Output captured from real programs answering Request.
func TestMatches(t *testing.T) {
	const m = "__rc_1234"
	for _, c := range []struct {
		name, out string
		want      []string
	}{
		{"python", "os.pa\r\nos.pardir\r\nos.path\r\nos.pathconf(\r\n>>> os.pa" + m + "\b\b\x1b[K",
			[]string{"os.pardir", "os.path", "os.pathconf("}},
		{"bc, empty line, files", "\r\n.git/\r\nLICENSE\r\nbash/\r\n" + m,
			[]string{".git/", "LICENSE", "bash/"}},
		{"gdb draws columns", "\x1b[7minfo b\x1b[27m\b\b\b\b\b\binfo b\r\nbookmarks    breakpoints  \r\n(gdb) info b" + m,
			[]string{"bookmarks", "breakpoints"}},
		{"no matches", "xyz\a" + m, nil},
	} {
		c0 := NewCompletion(m)
		// Arrives in pieces, splitting the marker.
		half := len(c.out) - 4
		c0.Write([]byte(c.out[:half]))
		c0.Write([]byte(c.out[half:]))
		if got := c0.Matches(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q", c.name, got)
		}
	}
}

func TestDone(t *testing.T) {
	c := NewCompletion("MARK")
	c.Write([]byte("a\r\nab\r\n> aMA"))
	select {
	case <-c.Done():
		t.Fatal("done before the marker")
	default:
	}
	c.Write([]byte("RK\b\b\b\b\b\x1b[K"))
	select {
	case <-c.Done():
	case <-time.After(time.Second):
		t.Fatal("not done after the marker and the line's erasure")
	}
	// Without the erasure, done shortly after the marker.
	c = NewCompletion("MARK")
	c.Write([]byte("x\r\nMARK"))
	select {
	case <-c.Done():
	case <-time.After(time.Second):
		t.Fatal("not done after the marker")
	}
}

func TestWord(t *testing.T) {
	for _, c := range []struct {
		before  string
		matches []string
		want    string
	}{
		{"print(os.pa", []string{"os.pardir", "os.path"}, "os.pa"},
		{"open('notes/al", []string{"alpha.txt"}, "al"},
		{"insert into t sel", []string{"SELECT "}, "sel"},
		{"x = ", []string{"abs", "all"}, ""},
	} {
		if got := Word(c.before, c.matches); got != c.want {
			t.Errorf("Word(%q) = %q; want %q", c.before, got, c.want)
		}
	}
}

func TestInputrc(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(home+"/.inputrc", []byte("set editing-mode vi\n"), 0o644)
	rc := Inputrc([]string{"HOME=" + home})
	if !strings.HasPrefix(rc, "$include "+home+"/.inputrc\n") {
		t.Errorf("doesn't include the user's inputrc first:\n%s", rc)
	}
	if !strings.Contains(rc, `"\e[57400~": possible-completions`) {
		t.Errorf("no completion binding:\n%s", rc)
	}
	// Not "8.2": see there.
	if !strings.Contains(rc, "$if version >= 8.0\n$if version >= 8.2\nset enable-active-region off\n$endif\n$endif\n") {
		t.Errorf("readline before 8.2 would complain:\n%s", rc)
	}
	if rc := Inputrc([]string{"HOME=" + home, "INPUTRC=" + home + "/.inputrc"}); !strings.HasPrefix(rc, "$include "+home+"/.inputrc") {
		t.Error("$INPUTRC not honored")
	}
}

// Readline starts in the right keymap for the user's editing mode, with our
// keys bound there. Checked with bash's readline, which honors $INPUTRC
// when line editing is on: `bind -v` names the current keymap, and `bind -p`
// lists its bindings. Bash resets the keymap from editing-mode after reading
// the file anyway; python doesn't, which package shell's
// TestCompleteInReadlineProgram covers.
func TestInputrcKeymap(t *testing.T) {
	for mode, keymap := range map[string]string{"emacs": "emacs", "vi": "vi-insert"} {
		home := t.TempDir()
		os.WriteFile(home+"/.inputrc", []byte("set editing-mode "+mode+"\n"), 0o644)
		rc := home + "/rc"
		os.WriteFile(rc, []byte(Inputrc([]string{"HOME=" + home})), 0o644)
		cmd := exec.Command("bash", "--norc", "-i", "-c", "bind -v; bind -p")
		cmd.Env = []string{"HOME=" + home, "INPUTRC=" + rc, "TERM=dumb"}
		out, _ := cmd.Output()
		// The ESC is shown as \e or \M-, depending on the keymap.
		if !strings.Contains(string(out), "set keymap "+keymap+"\n") || !strings.Contains(string(out), `[57400~": possible-completions`) {
			t.Errorf("%s mode: not in the %s keymap, or no binding there", mode, keymap)
		}
	}
}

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
