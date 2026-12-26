package shell

import (
	"strings"
	"testing"
)

func eachSh(t *testing.T, test func(t *testing.T, shell string)) { each(t, test, "ash", "dash") }

// What a command leaves for the next, as at a prompt, however it ends.
func TestShCarriesOver(t *testing.T) {
	eachSh(t, func(t *testing.T, shell string) {
		start(t, shell).check(
			step{"false", "", "", 1},
			step{"", "", "", 1},
			step{"# nothing to run", "", "", 1},
			step{"echo $?", "1\r\n", "", 0},
			step{"[ -t 0 ] && [ -t 1 ] && [ ! -t 2 ] && echo yes; echo hi >/dev/tty", "yes\r\nhi\r\n", "", 0},
			step{"foo=1; hi() { echo hi; }; alias yo='echo yo'; cd /; set -- a b", "", "", 0},
			step{"echo $foo $(hi) $PWD $#", "1 hi / 2\r\n", "", 0},
			step{"yo\necho two", "yo\r\ntwo\r\n", "", 0},
			step{"cat <<'EOF'\nit's \\ \"q\" $HOME `x` \x01\t é\nEOF", "it's \\ \"q\" $HOME `x` \x01\t é\r\n", "", 0},
			step{"echo no\nif then", "", "yntax error", 2}, // nothing runs
			step{"echo no; (", "", "yntax error", 2},
			step{"echo ${nope?gone}; echo no", "", "nope: gone", 2},
			step{"echo $?", "2\r\n", "", 0},
			step{"readonly r=1; r=2", "", "read only", 2},
			step{"break", "", "", 0},
			step{"exec >/dev/null 2>&1", "", "", 0},
			step{"PS1='$ ' PS2='> '; echo still here", "still here\r\n", "", 0},
			step{"set -x; echo traced", "traced\r\n", "+ echo traced\n", 0},
			step{"set +x", "", "+ set +x", 0}, // after a few lines of ours
			step{"echo " + strings.Repeat("y", 5000) + " | wc -c | tr -d ' '", "5001\r\n", "", 0},
			step{"echo end >&7 || true", "", "ad file descriptor", 0}, // our pipes aren't the command's
		)
	})
}

// The startup files are a login shell's, and an error in one is only its own.
func TestShStartup(t *testing.T) {
	eachSh(t, func(t *testing.T, shell string) {
		h := startIn(t, shell, newHome(t, files{
			".profile": "export ENV=$HOME/.shinit FROM=profile\necho loaded\nPS1='MY$ '\n${nope?gone}\n",
			".shinit":  "alias yo='echo yo'\n",
		}))
		h.check(step{cmd: "yo $FROM", stdout: "yo profile\r\n"})
		if got := h.stdout(0); !strings.Contains(got, "loaded") || strings.Contains(got, "MY$ MY$") {
			t.Errorf("startup output %q", got)
		}
	})
}

func TestShHistoryAndCompletion(t *testing.T) {
	eachSh(t, func(t *testing.T, shell string) {
		h := startIn(t, shell, newHome(t, files{
			".profile": "HISTFILE=~/hist\n", "hist": "from last time\n",
			"my dir/in/": "", "my file": "", ".hidden": "",
		}))
		h.run("echo hi")
		h.history("from last time", "echo hi")
		h.inserts("cat my", `my\ dir/`, `my\ file`)
		h.inserts("cat 'my", `'my dir/`, `'my file'`)
		h.inserts(`cat ~/my\ d`, `~/my\ dir/`)
		h.inserts(`cat my\ dir/`, `my\ dir/in/`)
		h.inserts("ls; mkdi", "mkdir")
		h.inserts("unali", "unalias")
		h.inserts("cat nosuch/")
	})
}
