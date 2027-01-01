package host

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
)

// A Conversation is one there has been with a coding agent.
type Conversation struct {
	ID      string `json:"id"`
	Dir     string `json:"dir"` // the folder it's in
	Title   string `json:"title"`
	Updated string `json:"updated"` // as the agent itself says it
	// Text is where in it what's looked for is: the first message with that,
	// about there. It's "" if only the title has it.
	Text string `json:"text,omitempty"`
}

// keptConversations read the files that an agent keeps a folder's conversations
// in, or with none, all, by its program: only those that have all of words, if there are any, in
// lower case. The Agent Client Protocol can list conversations, but only once
// the agent has been started, and it has no way to look in them.
var keptConversations = map[string]func(ctx context.Context, dir string, words []string) []Conversation{
	"claude-agent-acp": claudeConversations,
}

// Conversations finds those there have been in dir, or if that's "", in any, with the agent that command
// starts, the last first: all, or those that have what's looked for in a
// message, or in the title. It's false if we don't know where that agent keeps them.
func Conversations(ctx context.Context, command, dir, look string) ([]Conversation, bool) {
	for _, word := range strings.Fields(command) {
		if read := keptConversations[filepath.Base(word)]; read != nil {
			found := read(ctx, dir, strings.Fields(strings.ToLower(look)))
			slices.SortStableFunc(found, func(a, b Conversation) int { return strings.Compare(b.Updated, a.Updated) })
			return found, true
		}
	}
	return nil, false
}

// hasAll is whether text has each word, in any case.
func hasAll(text string, words []string) bool {
	text = strings.ToLower(text)
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
}

// around is a line of text about the first of words in it: that, with a little
// before it and as much after as a list may show.
func around(text string, words []string) string {
	const before, most = 30, 160
	line := []rune(strings.Join(strings.Fields(text), " "))
	lower := strings.ToLower(string(line))
	at := len(lower)
	for _, w := range words {
		if i := strings.Index(lower, w); i >= 0 {
			at = min(at, i)
		}
	}
	from := min(len([]rune(lower[:at])), len(line))
	start := max(0, from-before)
	for start > 0 && start < from && line[start-1] != ' ' {
		start++ // to a word's beginning
	}
	end := min(len(line), start+most)
	about := string(line[start:end])
	if start > 0 {
		about = "…" + about
	}
	if end < len(line) {
		about += "…"
	}
	return about
}
