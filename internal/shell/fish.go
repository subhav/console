package shell

import (
	_ "embed"
	"strings"
)

// Fish reads keys from the terminal in its own line editor. A request goes
// on fd 4, and requestKey, typed after it, has fish read and run it: see
// server.fish.

//go:embed server.fish
var fishScript string

// requestKey is bound to the function that reads requests. It's one of
// Unicode's private use characters, which fish reads as a key, as typed,
// without any escape sequence of a terminal.
const requestKey = "\U000F6973"

// fishRequest sends fish a request. s.mu is held.
func (s *Session) fishRequest(fields ...string) error {
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(f)
		b.WriteByte(0)
	}
	if _, err := s.req.WriteString(b.String()); err != nil {
		return err
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	_, err := s.ptmx.WriteString(requestKey)
	return err
}

// fishCompletions makes Completions of fish's candidates: insert,
// candidate and description for each.
func fishCompletions(fields []string) []Completion {
	items := make([]Completion, 0, len(fields)/3)
	for i := 0; i+2 < len(fields); i += 3 {
		insert, label := fields[i], fields[i+1]
		items = append(items, Completion{
			Label:  label,
			Insert: insert,
			Detail: fields[i+2],
			// Fish doesn't say, but these are words with more to come: a
			// directory, an option's "=", a "user@".
			NoSpace: strings.HasSuffix(label, "/") || strings.HasSuffix(label, "=") ||
				strings.HasSuffix(label, "@") || strings.HasSuffix(label, ":"),
		})
	}
	return items
}
