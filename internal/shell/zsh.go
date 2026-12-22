package shell

import (
	_ "embed"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

//go:embed server.zsh
var zshScript string

// zshDriver is zsh serving a session: it reads requests as lines of a file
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
	cmd := exec.Command(l.path, "--login", "--interactive", "-c", "builtin source "+shellWord(script))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.tty, l.tty, l.stderr
	cmd.Env = l.serverEnv()
	if err := z.givePipes(cmd, l); err != nil {
		return nil, err
	}
	return cmd, z.sendLine(l.nonce)
}

// run asks zsh to run a command. eval parses all of it before running any.
// s.mu is held.
func (z *zshDriver) run(id int, command string) error {
	line := fmt.Sprintf("__rc_start %d %s; {", id, ansiCQuote(command))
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
func (z *zshDriver) control(kind string, in *responses) {
	switch kind {
	case "history":
		entries := in.fields()
		if in.err == nil {
			slices.Reverse(entries)
			z.s.emit(Event{Kind: History, Entries: entries})
		}
	case "completions":
		req, fields := in.number(), in.fields()
		if in.err == nil {
			w := z.takeWord(req)
			z.s.emit(Event{Kind: Completions, Req: req, Word: w.raw, Items: zshCompletions(w, fields)})
		}
	}
}

// leadingVariable is a variable at the start of a word: $dir, ${dir}, $dir[1].
var leadingVariable = regexp.MustCompile(`^\$(\w+|\{\w+\}?)(\[\w+\])?`)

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
		// A variable, or one that starts a path, stays one if typed as one.
		// The rest is a file's name, which may be anything: $(rm -r ~), say.
		variable := ""
		if strings.HasPrefix(w.raw, "$") || strings.HasPrefix(w.raw, `"$`) {
			variable = leadingVariable.FindString(item)
		}
		c.Insert = quoteWord(item[len(variable):], w.quote, !c.NoSpace)
		if w.quote == 0 {
			c.Insert = variable + strings.ReplaceAll(c.Insert, `\=`, "=")
		} else {
			c.Insert = c.Insert[:1] + variable + c.Insert[1:]
		}
		items = append(items, c)
	}
	return items
}
