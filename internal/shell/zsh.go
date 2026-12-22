package shell

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Zsh reads requests as lines of a file it sources: see server.zsh.

//go:embed server.zsh
var zshScript string

// zshDriver is zsh serving a session.
type zshDriver struct {
	s     *Session
	words map[int]word // completion requests: the word each completes
}

// launch is zsh, to serve over ch, with fds as for fish. It sources
// server.zsh, a file in dir, once it has run the user's startup files.
func (*zshDriver) launch(path string, ch channel, env []string, dir string) (*exec.Cmd, error) {
	script := filepath.Join(dir, "server.zsh")
	if err := os.WriteFile(script, []byte(zshScript), 0o600); err != nil {
		return nil, err
	}
	cmd := exec.Command(path, "--login", "--interactive", "-c", "builtin source "+shellWord(script))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = ch.tty, ch.tty, ch.stderr
	cmd.ExtraFiles = []*os.File{ch.responses, ch.requests}
	cmd.Env = env
	return cmd, nil
}

// send writes a request that isn't a command as the line zsh reads: a call
// of the function that serves it in server.zsh.
func (z *zshDriver) send(fields ...string) error {
	var b strings.Builder
	b.WriteString("__rc_" + fields[0])
	for _, f := range fields[1:] {
		b.WriteString(" " + ansiCQuote(f))
	}
	b.WriteString("\n")
	_, err := io.WriteString(z.s.req, b.String())
	return err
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
	_, err := io.WriteString(z.s.req, line+" } always { __rc_finish }\n")
	return err
}

// ready: zsh's startup files have run, and left the modes each command
// starts with.
func (z *zshDriver) ready() { z.s.saveModes() }

// suggest answers none: only fish suggests.
func (z *zshDriver) suggest(req int, _ string) error {
	go z.s.emit(Event{Kind: Suggestion, Req: req})
	return nil
}

func (*zshDriver) exitCode() (int, bool) { return 0, false }

func (z *zshDriver) complete(req int, before string) error {
	_, cur, _ := splitWords(before)
	z.s.mu.Lock()
	z.words[req] = cur
	z.s.mu.Unlock()
	if err := z.s.request("complete", strconv.Itoa(req), before); err != nil {
		z.word(req)
		return err
	}
	return nil
}

// word takes the word that completion request req completes.
func (z *zshDriver) word(req int) word {
	z.s.mu.Lock()
	defer z.s.mu.Unlock()
	w := z.words[req]
	delete(z.words, req)
	return w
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
		w := z.word(id)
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
