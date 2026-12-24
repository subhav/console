package shell

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

//go:embed server.sh
var shScript string

// shDriver is a plain sh serving a session (see server.sh): it reads requests
// on stdin, as lines typed at a prompt. What bash and zsh do that it can't,
// completion and telling variables apart, is done here.
type shDriver struct {
	lineDriver
	path string // sh's
}

func (sh *shDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.sh", shScript)
	if err != nil {
		return nil, err
	}
	sh.path = l.path
	cmd := exec.Command(l.path, "-i")
	cmd.Stdin, cmd.Stderr = l.requests, l.tty
	cmd.ExtraFiles = []*os.File{l.tty, l.responses, l.stderr}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 2}
	cmd.Env = append(l.serverEnv(), "ENV="+script)
	// Startup files, as for a login shell, each a request of its own, so that
	// an error in one doesn't keep the shell from what follows.
	for _, line := range []string{
		"__rc_nonce=" + l.nonce,
		startupFile("/etc/profile"),
		startupFile(`"$HOME/.profile"`),
		startupFile(`"${ENV-}"`), // which they may set, for interactive ones
		"__rc_ready",
	} {
		if err := sh.sendLine(line); err != nil {
			return nil, err
		}
	}
	return cmd, nil
}

func startupFile(path string) string {
	return "if [ -r " + path + " ]; then command . " + path + " <&9 7>&- 8>&-; fi; __rc_prompt"
}

func (sh *shDriver) send(fields ...string) error {
	return sh.sendLine("{ " + shCall(fields...) + "; } </dev/null >/dev/null 2>&1")
}

// shCall is a request, as a line, or more, in its quotes.
func shCall(fields ...string) string {
	call := "__rc_" + fields[0]
	for _, f := range fields[1:] {
		call += " " + shellWord(f)
	}
	return call
}

// run asks sh to run a command. s.mu is held.
func (sh *shDriver) run(id int, command string) error {
	do := " && { __rc_return; "
	if !onlyComments(command) { // which leave $? be
		do += `eval "$__rc_cmd"; `
	}
	return sh.sendLine("{ " + shCall("start", strconv.Itoa(id), command, sh.path) + do +
		"} <&9 >&9 2>&8 7>&- 8>&- 9>&-; __rc_prompt $?; } 2>/dev/null")
}

// started has sh say how the command ended, once it has: it's what it reads
// next, whatever became of the line the command was in. Not sent before, as
// with an error sh drops what it has read.
func (sh *shDriver) started() { sh.sendLine("{ __rc_finish $?; } 2>/dev/null") }

func (sh *shDriver) complete(req int, before string) error {
	words, cur, _ := splitWords(before)
	kind := "file"
	if len(words) == 0 && !strings.Contains(cur.value, "/") {
		kind = "command"
	}
	return sh.askCompletions(req, cur, kind)
}

func (sh *shDriver) control(kind string, in *responses) {
	switch kind {
	case "history":
		text := in.field()
		if in.err == nil {
			sh.s.emit(Event{Kind: History, Entries: strings.FieldsFunc(text, func(r rune) bool { return r == '\n' })})
		}
	case "set":
		exported, set, known := parseSet(in.field()), parseSet(in.field()), parseSet(in.field())
		if in.err == nil {
			sh.s.emit(Event{Kind: Variables, Variables: sorted(shVariables(exported, set, known))})
		}
	case "completions":
		req, kind, dir, path, home := in.number(), in.field(), in.field(), in.field(), in.field()
		if in.err != nil {
			return
		}
		w := sh.takeWord(req)
		var items []Completion
		if kind == "command" {
			items = wordCompletions(w, commandsNamed(w.value, dir, path), false, false)
		} else {
			items = wordCompletions(w, filesNamed(w, dir, home), true, false)
		}
		sh.s.emit(Event{Kind: Completions, Req: req, Word: w.raw, Items: items})
	}
}

// The shell's own commands, that it's of use to complete.
var shBuiltins = []string{"alias", "command", "exec", "exit", "export", "jobs", "read", "readonly", "trap", "type", "ulimit", "umask", "unalias", "unset", "wait"}

// commandsNamed are the commands whose names start with prefix, in path, a
// $PATH, for a shell in dir.
func commandsNamed(prefix, dir, path string) []string {
	var names []string
	for _, name := range shBuiltins {
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	for _, in := range filepath.SplitList(path) {
		if !filepath.IsAbs(in) {
			in = filepath.Join(dir, in)
		}
		entries, _ := os.ReadDir(in)
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), prefix) {
				continue
			}
			if fi, err := os.Stat(filepath.Join(in, e.Name())); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
				names = append(names, e.Name())
			}
		}
	}
	return names
}

// filesNamed are the files whose paths start with w, for a shell in dir, with
// a "/" after a directory's.
func filesNamed(w word, dir, home string) []string {
	parent, prefix := filepath.Split(w.value)
	in := parent
	if strings.HasPrefix(w.raw, "~/") {
		in = home + in[1:]
	} else if !filepath.IsAbs(in) {
		in = filepath.Join(dir, in)
	}
	entries, _ := os.ReadDir(in)
	var files []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || strings.HasPrefix(name, ".") && prefix == "" {
			continue
		}
		if fi, err := os.Stat(filepath.Join(in, name)); err == nil && fi.IsDir() {
			name += "/"
		}
		files = append(files, parent+name)
	}
	return files
}

// parseSet reads what set, or export -p, writes: a variable a line, its value
// quoted if it must be, and maybe going on over lines.
func parseSet(text string) []Variable {
	var vars []Variable
	for text != "" {
		var value strings.Builder
		text = strings.TrimPrefix(text, "export ")
		end := strings.IndexAny(text, "=\n")
		if end < 0 || text[end] == '\n' { // exported, but not set
			_, text, _ = strings.Cut(text, "\n")
			continue
		}
		name := text[:end]
		var quote byte
		i := end + 1
		for ; i < len(text) && (quote != 0 || text[i] != '\n'); i++ {
			switch c := text[i]; {
			case quote == 0 && (c == '\'' || c == '"'):
				quote = c
			case quote != 0 && c == quote:
				quote = 0
			default:
				value.WriteByte(c)
			}
		}
		vars = append(vars, Variable{Name: name, Value: value.String()})
		text = text[min(i+1, len(text)):]
	}
	return vars
}

// shVariables are those exported, and those set besides the ones known at
// first, and ours.
func shVariables(exported, set, known []Variable) []Variable {
	has := func(vars []Variable, name string) bool {
		return slices.ContainsFunc(vars, func(v Variable) bool { return v.Name == name })
	}
	var vars []Variable
	for _, v := range set {
		v.Exported = has(exported, v.Name)
		if v.Exported || !strings.HasPrefix(v.Name, "__rc_") && !has(known, v.Name) && v.Name != "_" {
			vars = append(vars, v)
		}
	}
	return vars
}
