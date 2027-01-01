package host

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// Claude keeps a conversation in ~/.claude/projects/<its folder>/<its ID>.jsonl,
// a record a line: what was said, among what its tools did, which is most of it.
// This is as Claude's own library reads them (@anthropic-ai/claude-agent-sdk).

// A claudeRecord is a line, of the kinds that matter here.
type claudeRecord struct {
	Type        string
	CWD         string
	IsMeta      bool // not the user's words, but said as if they were
	IsSidechain bool // a subagent's
	// IsCompactSummary is for what stands for all before it, once that's too long.
	IsCompactSummary bool
	Message          struct{ Content json.RawMessage }

	CustomTitle, AITitle, LastPrompt, Summary string
}

var (
	claudeID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\.jsonl$`)
	notAlnum = regexp.MustCompile(`[^a-zA-Z0-9]`)
)

func claudeConversations(ctx context.Context, dir string, words []string) []Conversation {
	home, _ := os.UserHomeDir()
	projects := filepath.Join(cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")), "projects")
	if real, err := filepath.EvalSymlinks(dir); dir != "" && err == nil {
		dir = real
	}
	name := notAlnum.ReplaceAllString(dir, "-")
	if len(name) > 200 { // it's cut, with a hash of all of it after that
		name = name[:200] + "-*"
	}
	if dir == "" {
		name = "*"
	}
	paths, _ := filepath.Glob(filepath.Join(projects, name, "*.jsonl"))
	paths = slices.DeleteFunc(paths, func(p string) bool { return !claudeID.MatchString(filepath.Base(p)) })

	found := make([]*Conversation, len(paths))
	turns := make(chan struct{}, runtime.GOMAXPROCS(0))
	var all sync.WaitGroup
	for i, path := range paths {
		turns <- struct{}{}
		all.Go(func() {
			defer func() { <-turns }()
			found[i] = claudeConversation(ctx, path, dir, words)
		})
	}
	all.Wait()
	list := []Conversation{}
	for _, c := range found {
		if c != nil {
			list = append(list, *c)
		}
	}
	return list
}

// claudeConversation reads one, unless it's another folder's, whose name comes
// to the same, or hasn't the words.
func claudeConversation(ctx context.Context, path, dir string, words []string) *Conversation {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return nil
	}
	// Its folder and its title are said again and again: they're at its start, or its end.
	const part = 64 << 10
	titles, cwd, first := claudeRecord{}, "", ""
	note := func(r claudeRecord) {
		cwd = cmp.Or(cwd, r.CWD)
		titles.CustomTitle = cmp.Or(r.CustomTitle, titles.CustomTitle)
		titles.AITitle = cmp.Or(r.AITitle, titles.AITitle)
		titles.LastPrompt = cmp.Or(r.LastPrompt, titles.LastPrompt)
		titles.Summary = cmp.Or(r.Summary, titles.Summary)
		if first == "" && r.Type == "user" {
			first = r.said()
		}
	}
	claudeRecords(ctx, io.LimitReader(f, part), nil, note)
	if stat.Size() > part {
		claudeRecords(ctx, io.NewSectionReader(f, max(part, stat.Size()-part), part), nil, note)
	}
	title := cmp.Or(titles.CustomTitle, titles.AITitle, titles.LastPrompt, titles.Summary, first)
	if title == "" || cwd == "" || dir != "" && cwd != dir {
		return nil
	}
	title, _, _ = strings.Cut(strings.TrimSpace(title), "\n")
	c := &Conversation{
		ID: strings.TrimSuffix(filepath.Base(path), ".jsonl"), Dir: cwd, Title: title,
		Updated: stat.ModTime().UTC().Format("2006-01-02T15:04:05.000Z"),
	}
	if len(words) == 0 {
		return c
	}
	inside, stop := context.WithCancel(ctx)
	defer stop()
	f.Seek(0, io.SeekStart)
	claudeRecords(inside, f, words, func(r claudeRecord) {
		// What it's named after says no more than its name.
		if text := r.said(); c.Text == "" && text != "" && strings.TrimSpace(text) != title && hasAll(text, words) {
			c.Text = around(text, words)
			stop()
		}
	})
	if c.Text == "" && !hasAll(title, words) {
		return nil
	}
	return c
}

// said is what the user or Claude says in a record; "" for any other, and for
// what isn't the user's own, such as a command's output.
func (r claudeRecord) said() string {
	if r.Type != "user" && r.Type != "assistant" || r.IsMeta || r.IsSidechain || r.IsCompactSummary {
		return ""
	}
	var text string
	if json.Unmarshal(r.Message.Content, &text) != nil {
		var parts []struct{ Type, Text string }
		json.Unmarshal(r.Message.Content, &parts)
		var said []string
		for _, p := range parts {
			if p.Type == "text" {
				said = append(said, p.Text)
			}
		}
		text = strings.Join(said, "\n")
	}
	if r.Type == "user" && strings.HasPrefix(text, "<") {
		return ""
	}
	return text
}

// claudeRecords reads records, till ctx is done: with words, only messages that
// may have them all. Reading what a record says takes far longer than
// passing it by, so that's found out from its line.
func claudeRecords(ctx context.Context, in io.Reader, words []string, read func(claudeRecord)) {
	lines := bufio.NewReaderSize(in, 256<<10)
	var long []byte // a line that's longer than that
	for ctx.Err() == nil {
		line, err := lines.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = append(long, line...)
			continue
		}
		if len(long) > 0 {
			line = append(long, line...)
			long = long[:0]
		}
		if words == nil || mayHave(line, words) {
			var r claudeRecord
			if json.Unmarshal(line, &r) == nil {
				read(r)
			}
		}
		if err != nil {
			return
		}
	}
}

func mayHave(line []byte, words []string) bool {
	if !bytes.Contains(line, []byte(`"type":"text"`)) && !bytes.Contains(line, []byte(`"content":"`)) || bytes.Contains(line, []byte(`"type":"tool_result"`)) {
		return false
	}
	line = bytes.ToLower(line)
	return !slices.ContainsFunc(words, func(w string) bool {
		return !strings.ContainsAny(w, "\"\\<>&") && !bytes.Contains(line, []byte(w)) // those may be written another way
	})
}
