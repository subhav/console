package shell

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

//go:embed server.zsh
var zshScript string

// zshDriver is zsh: it reads requests as lines of a file
// it sources (see server.zsh).
type zshDriver struct{ lineDriver }

// launch is zsh, to serve: fds 0 and 1 are the terminal, and 2 commands'
// stderr; see givePipes for the others. It sources server.zsh once it has run
// the user's startup files.
func (z *zshDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.zsh", zshScript)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(l.path, "--login", "--interactive", "-c", "builtin source "+shellWord(z.s.path(script)))
	cmd.Stdout, cmd.Stderr = l.tty, l.stderr
	if !newToZsh(l.env) { // who has the terminal once it has started: see server.zsh
		cmd.Stdin = l.tty
	}
	cmd.Env = l.serverEnv()
	if err := z.givePipes(cmd, l); err != nil {
		return nil, err
	}
	return cmd, z.sendLine(l.nonce)
}

// newToZsh reports whether the user has none of zsh's startup files. It would ask them
// what to have in some, before it's ready, if its stdin were a terminal.
func newToZsh(env []string) bool {
	dir, _ := lookupEnv(env, "ZDOTDIR")
	if dir == "" {
		dir, _ = lookupEnv(env, "HOME")
	}
	return !slices.ContainsFunc([]string{".zshenv", ".zprofile", ".zshrc", ".zlogin"}, func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	})
}

// send leaves a request the terminal: zsh's line editor, which completes, needs
// it.
func (z *zshDriver) send(fields ...string) error { return z.sendLine(z.call(fields...)) }

// run asks zsh to run a command. eval parses all of it before running any.
// s.mu is held.
func (z *zshDriver) run(id int, command string) error {
	line := z.call("start", strconv.Itoa(id), command) + "; {"
	if onlyComments(command) {
		line += " __rc_return $__rc_status"
	} else {
		line += ` builtin eval '{ [[ -z $__rc_xtrace ]] || setopt xtrace; __rc_begin "$__rc_last" } 2>/dev/null; '"$__rc_cmd"; () { __rc_end "$@" } $? "$_" 2>/dev/null`
	}
	return z.sendLine(line + ` } always { { __rc_finish; __rc_xtrace=${options[xtrace]:#off}; unsetopt xtrace } 2>/dev/null }`)
}

func (z *zshDriver) complete(req int, before string) error {
	_, cur, _ := splitWords(before)
	return z.askCompletions(req, cur, before)
}

// control handles zsh's answers to history and completion requests.
func (z *zshDriver) control(kind string, in *responses) Event {
	switch kind {
	case "history":
		entries := in.fields()
		slices.Reverse(entries)
		return History{Entries: entries}
	case "completions":
		req, fields := in.number(), in.fields()
		w := z.takeWord(req)
		return Completions{Req: req, Word: w.raw, Items: zshCompletions(w, fields)}
	}
	return nil
}

// zshCompletions makes Completions of w of zsh's matches, three fields each:
// the whole word, unquoted, what it is, and its flags (see server.zsh). In
// zsh's order, each once.
func zshCompletions(w word, fields []string) []Completion {
	seen := map[string]bool{}
	var items []Completion
	for ; len(fields) >= 3 && len(items) < maxItems; fields = fields[3:] {
		item, detail, flags := fields[0], fields[1], fields[2]
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		c := Completion{Label: item, Insert: item, Detail: detail}
		c.NoSpace = strings.Contains(flags, "s") || strings.HasSuffix(item, "/")
		if strings.Contains(flags, "f") {
			c.Label = baseName(item)
		}
		c.Insert = quoteItem(item, w, !c.NoSpace)
		if w.quote == 0 {
			c.Insert = strings.ReplaceAll(c.Insert, `\=`, "=")
		}
		items = append(items, c)
	}
	return items
}
