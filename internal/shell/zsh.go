package shell

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Zsh reads requests as lines of a file it sources: see server.zsh.

//go:embed server.zsh
var zshScript string

// zshDriver is zsh serving a session.
type zshDriver struct{ lineDriver }

// launch is zsh, to serve: fds 0 and 1 are the terminal, 2 commands' stderr,
// 3 for responses and 4 for requests. It sources server.zsh once it has run
// the user's startup files.
func (*zshDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.zsh", zshScript)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(l.path, "--login", "--interactive", "-c", "builtin source "+shellWord(script))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.tty, l.tty, l.stderr
	cmd.ExtraFiles = []*os.File{l.responses, l.requests}
	cmd.Env = l.serverEnv()
	return cmd, nil
}

// run asks zsh to run a command. eval parses all of it before running any.
// s.mu is held.
func (z *zshDriver) run(id int, command string) error {
	line := fmt.Sprintf("__rc_start %d %s; {", id, ansiCQuote(command))
	if onlyComments(command) {
		line += " __rc_return $__rc_status"
	} else {
		line += ` builtin eval "$__rc_cmd"`
	}
	return z.sendLine(line + " } always { __rc_finish }")
}

func (z *zshDriver) complete(req int, before string) error {
	_, cur, _ := splitWords(before)
	return z.askCompletions(req, cur, before)
}

// control handles zsh's answers to history and completion requests.
func (z *zshDriver) control(kind string, in *responses) error {
	switch kind {
	case "history":
		entries, err := in.fields()
		if err != nil {
			return err
		}
		slices.Reverse(entries)
		z.s.emit(Event{Kind: History, Entries: entries})
	case "completions":
		idStr, _ := in.field()
		id, _ := strconv.Atoi(idStr)
		fields, err := in.fields()
		if err != nil {
			return err
		}
		w := z.takeWord(id)
		z.s.emit(Event{Kind: Completions, Req: id, Word: w.raw, Items: zshCompletions(w, fields)})
	}
	return nil
}

// zshCompletions makes Completions of w of zsh's matches, three fields each:
// the whole word, unquoted, what it is, and its flags (see server.zsh). In
// zsh's order, each once.
func zshCompletions(w word, fields []string) []Completion {
	seen := map[string]bool{}
	var items []Completion
	for ; len(fields) >= 3 && len(items) < 1000; fields = fields[3:] {
		item, detail, flags := fields[0], fields[1], fields[2]
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		c := Completion{Label: item, Insert: item, Detail: detail}
		c.NoSpace = strings.Contains(flags, "s") || strings.HasSuffix(item, "/")
		if strings.Contains(flags, "f") {
			c.Label = path.Base(item)
			if strings.HasSuffix(item, "/") {
				c.Label += "/"
			}
		}
		// A variable, or a path that starts with one, is as typed.
		if !strings.HasPrefix(item, "$") {
			c.Insert = quoteWord(item, w.quote, !c.NoSpace)
			if w.quote == 0 {
				c.Insert = strings.ReplaceAll(c.Insert, `\=`, "=")
			}
		}
		items = append(items, c)
	}
	return items
}
