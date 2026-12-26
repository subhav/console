package shell

import (
	"os"
	"strings"
	"testing"
)

// What a command leaves for the next, as at a prompt, however it ends.
func TestZshCarriesOver(t *testing.T) {
	start(t, "zsh").check(
		step{"(exit 3)", "", "", 3},
		step{"# nothing to run", "", "", 3},
		step{"echo $?", "3\r\n", "", 0},
		step{"mkdir -p some/dir", "", "", 0},
		step{"echo $_", "some/dir\r\n", "", 0},
		step{"typeset foo=1; bar=2; hi() { echo hi }; alias yo='echo yo'; cd /", "", "", 0},
		step{"echo $foo $bar $(hi) $PWD", "1 2 hi /\r\n", "", 0},
		step{"yo\necho two", "yo\r\ntwo\r\n", "", 0},
		step{"return 4", "", "", 4},
		step{"echo $?", "4\r\n", "", 0},
		step{"echo no; (", "", "parse error", 1},
		step{"echo ${nope?gone}; echo no", "", "nope: gone", 1},
		step{"break", "", "not in while", 1},
		step{`echo 'a!!b' "$(printf 'é\t\\')"`, "a!!b é\t\\\r\n", "", 0},
		step{"setopt sh_word_split no_nomatch xtrace; unsetopt xtrace", "", "+(eval):1> unsetopt xtrace\n", 0},
		step{"x='a b'; print -l $x", "a\r\nb\r\n", "", 0},
		step{"ls -d /dev/fd/{3..20} 2>/dev/null | cat", "", "", 0}, // Go's pipes aren't the command's
		// A trace is of the command alone.
		step{"set -x", "", "", 0},
		step{"echo traced", "traced\r\n", "+(eval):1> echo traced\n", 0},
		step{"set +x", "", "+(eval):1> set +x\n", 0},
		step{"echo quiet", "quiet\r\n", "", 0},
		step{"set -u; echo $nope", "", "(eval):1: nope: parameter not set\n", 1},
		step{"echo fine", "fine\r\n", "", 0},
	)
}

func TestZshPasswordMode(t *testing.T) {
	h := start(t, "zsh")
	id := h.begin(`read -s "pw?pw: "; echo "got $pw"`)
	until(h, func(e Mode) bool { return !e.Echo })
	h.input(id, "secret\r")
	if e := h.exit(id); !strings.Contains(e.stdout, "got secret") {
		t.Errorf("%+v", e)
	}
}

// The startup files run, with the terminal, and the user's hooks run as at
// a prompt, with the user's options, around commands alone.
func TestZshStartupAndHooks(t *testing.T) {
	h := startIn(t, "zsh", newHome(t, files{
		".zprofile": "export PROFILE=1\n",
		".zshrc": `
[[ -t 0 && -t 1 && -o interactive && -o login ]] && RC=$PROFILE
setopt extended_glob
alias -g print=broken printf=broken
precmd() { echo "precmd $?" >>~/log }
post() { local s=$?; [[ aab == a#b ]] && echo "post $s" >>~/log }
pre() { echo "pre $1" >>~/log }
precmd_functions+=(post) preexec_functions+=(pre)
`}))
	h.check(step{"echo $RC; false", "1\r\n", "", 1})
	h.history("echo $RC; false")
	h.complete("ech")
	h.run("precmd_functions=()")
	want := "precmd 0\npost 0\n" + // before the first prompt
		"pre echo $RC; false\nprecmd 1\npost 1\n" +
		"pre precmd_functions=()\nprecmd 0\n"
	if log := h.read("log"); log != want {
		t.Errorf("hooks:\n%s\nwant:\n%s", log, want)
	}
}

func TestZshHistory(t *testing.T) {
	h := startIn(t, "zsh", newHome(t, files{
		".zshrc":       "HISTFILE=~/.zsh_history HISTSIZE=100 SAVEHIST=100\nsetopt hist_ignore_space\n",
		".zsh_history": "before\n",
	}))
	h.run("echo one")
	h.run(" echo hidden")
	h.run("echo two\necho three")
	h.history("before", "echo one", "echo two\necho three")
	// As each command runs, not only as zsh exits.
	if got, want := h.read(".zsh_history"), "before\necho one\necho two\\\necho three\n"; got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
}

func TestZshComplete(t *testing.T) {
	h := startIn(t, "zsh", newHome(t, files{
		"my dir/sub/": "", "my file": "", "a=b": "",
		".zshrc": `
_greet() { _describe greeting '(hello:a\ greeting bye:a\ farewell)' }
autoload -Uz compinit; compinit -D -u; compdef _greet greet
`}))
	h.completes("ls my", "my", Completion{Label: "my dir/", Insert: `my\ dir/`, NoSpace: true})
	h.completes("ls my", "my", Completion{Label: "my file", Insert: `my\ file`})
	h.completes("ls 'my f", "'my f", Completion{Label: "my file", Insert: "'my file'"})
	h.completes(`ls my\ dir/`, `my\ dir/`, Completion{Label: "sub/", Insert: `my\ dir/sub/`, NoSpace: true})
	h.completes(`ls "my dir/`, `"my dir/`, Completion{Label: "sub/", Insert: `"my dir/sub/`, NoSpace: true})
	h.completes("ls ~/my", "~/my", Completion{Label: "my file", Insert: `~/my\ file`})
	h.completes("ls $HOME/a", "$HOME/a", Completion{Label: "a=b", Insert: "$HOME/a=b"})
	h.completes("echo x; ls a", "a", Completion{Label: "a=b", Insert: "a=b"})
	h.completes("echo $HOM", "$HOM", Completion{Label: "$HOME", Insert: "$HOME"})
	h.completes("greet ", "", Completion{Label: "hello", Insert: "hello", Detail: "a greeting"})
	h.completes("compin", "compin", Completion{Label: "compinit", Insert: "compinit"})
	h.alive()
	if got := h.stdout(0); got != "" {
		t.Errorf("completing wrote %q", got)
	}
}

// With no startup files, zsh doesn't ask the user to make some, and
// completes all the same.
func TestZshBare(t *testing.T) {
	h := start(t, "zsh")
	h.run("touch file")
	h.inserts("ls f", "file")
	// Nor does it leave files behind.
	if fs, _ := os.ReadDir(h.home); len(fs) != 1 {
		t.Errorf("files: %v", fs)
	}
}
