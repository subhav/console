package shell

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// word is a word of a command line: as typed, and as bash would see it.
// For the word being completed, as typed up to the cursor.
type word struct {
	raw   string // as typed, from its start to the cursor
	value string // with quotes and backslashes removed
	quote byte   // the quote still open at the cursor: 0, '\'' or '"'
}

// Words that leave the next word in command position.
var keywords = map[string]bool{
	"!": true, "{": true, "if": true, "then": true, "else": true, "elif": true,
	"while": true, "until": true, "do": true, "time": true,
}

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// splitWords splits the end of a command line for completion, roughly as
// bash would: the words of the last simple command before the cursor, the
// word at the cursor, and that command's text, for COMP_LINE. Keywords and
// variable assignments before the command name are dropped, so words[0] is
// the command. It understands quotes, backslashes and the operators that
// start a new command, not expansions or redirections.
func splitWords(before string) (words []word, cur word, line string) {
	start := 0 // of the current word
	cmdStart := 0
	var value strings.Builder
	inWord := false
	var quote byte

	begin := func(i int) {
		if !inWord {
			inWord = true
			start = i
		}
	}
	endWord := func(end int) {
		if inWord {
			words = append(words, word{raw: before[start:end], value: value.String()})
		}
		value.Reset()
		inWord = false
	}
	for i := 0; i < len(before); i++ {
		c := before[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				value.WriteByte(c)
			}
		case quote == '"':
			switch {
			case c == '"':
				quote = 0
			case c == '\\' && i+1 < len(before) && strings.IndexByte("$`\"\\\n", before[i+1]) >= 0:
				i++
				value.WriteByte(before[i])
			default:
				value.WriteByte(c)
			}
		case c == '\\':
			begin(i)
			if i+1 < len(before) {
				i++
				value.WriteByte(before[i])
			}
		case c == '\'' || c == '"':
			begin(i)
			quote = c
		case c == ' ' || c == '\t':
			endWord(i)
		case strings.IndexByte(";&|()`\n", c) >= 0:
			endWord(i)
			words = nil
			cmdStart = i + 1
		default:
			begin(i)
			value.WriteByte(c)
		}
	}
	if !inWord {
		start = len(before)
	}
	for len(words) > 0 && (keywords[words[0].value] || assignment.MatchString(words[0].value)) {
		words = words[1:]
	}
	if len(words) == 0 {
		words = nil
	}
	cur = word{raw: before[start:], value: value.String(), quote: quote}
	return words, cur, strings.TrimLeft(before[cmdStart:], " \t")
}

// completions turns bash's candidates into ones to show and insert: sorted,
// without duplicates, quoted to match how the word was typed when they're
// file names (as readline does with -o filenames), and directories marked
// with a "/" and no space after them.
func completions(w word, items []string, opts string) []Completion {
	filenames := strings.Contains(opts, "filenames")
	nospace := strings.Contains(opts, "nospace")
	slices.Sort(items)
	items = slices.Compact(items)
	if len(items) > 1000 {
		items = items[:1000]
	}
	out := make([]Completion, 0, len(items))
	for _, item := range items {
		if item == "" {
			continue
		}
		c := Completion{Label: item, Insert: item, NoSpace: nospace || strings.HasSuffix(item, "/")}
		if filenames {
			c.Label = path.Base(item)
			if strings.HasSuffix(item, "/") {
				c.Label += "/"
			}
			c.Insert = quoteWord(item, w.quote, !c.NoSpace)
		} else if w.quote != 0 {
			c.Insert = quoteWord(item, w.quote, !c.NoSpace)
		}
		out = append(out, c)
	}
	return out
}

// quoteWord quotes s for the shell in the style it was started in: inside
// single or double quotes, or with backslashes. A finished word gets its
// closing quote; one that goes on (a directory) is left open.
func quoteWord(s string, quote byte, finished bool) string {
	var b strings.Builder
	switch quote {
	case '\'':
		b.WriteString("'" + strings.ReplaceAll(s, "'", `'\''`))
	case '"':
		b.WriteByte('"')
		for i := 0; i < len(s); i++ {
			if strings.IndexByte("$`\"\\", s[i]) >= 0 {
				b.WriteByte('\\')
			}
			b.WriteByte(s[i])
		}
	default:
		for i := 0; i < len(s); i++ {
			special := strings.IndexByte(" \t\n'\"\\$`!&;|<>()*?[]#{}=", s[i]) >= 0
			if special || (s[i] == '~' && i > 0) {
				b.WriteByte('\\')
			}
			b.WriteByte(s[i])
		}
		return b.String()
	}
	if finished {
		b.WriteByte(quote)
	}
	return b.String()
}

// An entry's first line in `history` output: its number, "*" if modified,
// and the time, which __rc_history sets to "\x1f" ("??" if it has none).
var historyEntry = regexp.MustCompile(`^ *[0-9]+[* ] (?:\x1f|\?\?)`)

// parseHistory splits the output of __rc_history into entries, oldest first.
func parseHistory(text string) []string {
	var entries []string
	for _, line := range strings.Split(text, "\n") {
		if m := historyEntry.FindString(line); m != "" {
			entries = append(entries, line[len(m):])
		} else if len(entries) > 0 {
			entries[len(entries)-1] += "\n" + line
		}
	}
	return entries
}
