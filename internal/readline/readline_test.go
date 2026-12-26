package readline

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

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
