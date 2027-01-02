//go:build unix

package shell

import (
	"strings"
	"testing"
	"time"

	"github.com/raggedy/console/internal/vt"
)

func TestAnswer(t *testing.T) {
	colors := Colors{Fg: "#1b1b1b", Bg: "#fff"}
	for in, want := range map[string]string{
		"\x1b[c":          "\x1b[?62;22c",
		"\x1b[0c":         "\x1b[?62;22c",
		"\x1b[>c":         "", // secondary: not ours
		"\x1b[5n":         "\x1b[0n",
		"\x1b[6n":         "\x1b[30;1R",
		"\x1b]11;?\a":     "\x1b]11;rgb:ffff/ffff/ffff\x1b\\",
		"\x1b]10;?\x1b\\": "\x1b]10;rgb:1b1b/1b1b/1b1b\x1b\\",
		"\x1b]10;?;?\a":   "\x1b]10;rgb:1b1b/1b1b/1b1b\x1b\\\x1b]11;rgb:ffff/ffff/ffff\x1b\\",
		"\x1b]11;#000\a":  "", // sets, doesn't ask
		"\x1b]4;1;?\a":    "",
		"\x1b[1;31m":      "",
		"\x1b]7501;?\a":   vt.ReportAnswer,
	} {
		var sc vt.Scanner
		got := ""
		if _, found := sc.Next([]byte(in)); found == vt.Seq {
			got = answer(&sc.Seq, 30, colors)
		}
		if got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if !ValidColor("#1E1e1e") || !ValidColor("#fff") || ValidColor("1e1e1e") || ValidColor("#12345") {
		t.Error("ValidColor")
	}
}

// A program asking the terminal is answered at once, in the order it
// asked, and not while it's on the alternate screen, whose terminal (the
// client's xterm.js) answers.
func TestQueriesAnswered(t *testing.T) {
	h := start(t, "bash")
	h.s.SetColors(Colors{Fg: "#ffffff", Bg: "#1e1e1e"})
	const ask = `stty -icanon -echo; printf '\e]11;?\a\e[6n'; IFS= read -rs -d R -t 2 a; stty sane; printf '%q\n' "$a"`
	start := time.Now()
	if got, want := h.run(ask).stdout, `$'\E]11;rgb:1e1e/1e1e/1e1e\E\\\E[24;1'`+"\r\n"; !strings.HasSuffix(got, want) {
		t.Errorf("answers %q, want %q", got, want)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
	e := h.run(`stty -icanon -echo; printf '\e[?1049h\e[6n'; IFS= read -rs -d R -t 0.5 a; printf '\e[?1049l'; stty sane; echo "[$a]"`)
	if !strings.HasSuffix(e.stdout, "[]\r\n") {
		t.Errorf("answered on the alternate screen: %+v", e)
	}
}
