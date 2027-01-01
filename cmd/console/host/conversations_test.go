package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConversations(t *testing.T) {
	config, dir := t.TempDir(), "/src/my.cache"
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	project := filepath.Join(config, "projects", "-src-my-cache")
	os.MkdirAll(project, 0o755)
	written := time.Date(2030, 1, 2, 3, 4, 5, 678e6, time.UTC)
	keep := func(n string, days int, lines ...string) {
		path := filepath.Join(project, n+"1111111-1111-1111-1111-111111111111.jsonl")
		os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
		at := written.AddDate(0, 0, -days)
		os.Chtimes(path, at, at)
	}
	asked := func(text string) string {
		return `{"type":"user","cwd":"/src/my.cache","message":{"role":"user","content":"` + text + `"}}`
	}
	const answered = `{"type":"assistant","cwd":"/src/my.cache","message":{"content":[{"type":"text","text":"An Expired entry stays,\nso Len counts it."}]}}`
	keep("a", 0, asked("Why does Len\\ncount them?"), answered)
	keep("b", 1, asked("<command-name>/clear</command-name>"), `{"type":"user","isMeta":true,"cwd":"/src/my.cache","message":{"content":"expired"}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","content":"expired"}]}}`, asked("Fix it"), `{"type":"ai-title","aiTitle":"Named by Claude"}`, `{"type":"ai-title","aiTitle":"Expired tokens"}`)
	keep("c", 2, strings.ReplaceAll(asked("expired"), "my.cache", "my-cache")) // of another folder
	keep("d", 3, strings.Repeat(`{"type":"attachment","text":"`+strings.Repeat("x", 300_000)+`"}`+"\n", 2)+asked("Said \\\"late\\\" on"), `{"type":"custom-title","customTitle":"Long"}`)
	os.WriteFile(filepath.Join(project, "agent-1.jsonl"), []byte(asked("expired")), 0o600)

	for _, test := range []struct{ look, want string }{
		{"", "a:Why does Len: b:Expired tokens: d:Long:"},
		{"expired", "a:Why does Len:An Expired entry stays, so Len counts it. b:Expired tokens:"},
		{"LEN  counts", "a:Why does Len:An Expired entry stays, so Len counts it."},
		{"fix", "b:Expired tokens:Fix it"},
		{"why does", "a:Why does Len:Why does Len count them?"},
		{"long", "d:Long:"},
		{`"late"`, `d:Long:Said "late" on`},
		{"nowhere", ""},
	} {
		found, ok := Conversations(context.Background(), "npx @agentclientprotocol/claude-agent-acp", dir, test.look)
		var got []string
		for _, c := range found {
			got = append(got, c.ID[:1]+":"+c.Title+":"+c.Text)
		}
		if s := strings.Join(got, " "); !ok || s != test.want {
			t.Errorf("%q: %q, want %q", test.look, s, test.want)
		}
	}
	all, _ := Conversations(context.Background(), "claude-agent-acp", "", "")
	if len(all) != 4 || all[2].Dir != "/src/my-cache" {
		t.Errorf("in any folder: %v", all)
	}
	found, _ := Conversations(context.Background(), "claude-agent-acp", dir, "counts")
	if found[0].Updated != "2030-01-02T03:04:05.678Z" { // as JavaScript says it
		t.Error(found[0].Updated)
	}
	if _, ok := Conversations(context.Background(), "other-acp", dir, ""); ok {
		t.Error("another agent's were found")
	}
}

func TestAround(t *testing.T) {
	long := strings.Repeat("word ", 100)
	for _, test := range []struct{ text, want string }{
		{"one\n two", "one two"},
		{long + "here it is " + long, "…word word word word word word here it is " + strings.TrimSpace(strings.Repeat("word ", 24)) + "…"},
		{"ÉÉ here", "ÉÉ here"},
	} {
		if got := around(test.text, []string{"here"}); got != test.want {
			t.Errorf("got  %q\nwant %q", got, test.want)
		}
	}
}
