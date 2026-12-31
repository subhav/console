package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestConversations(t *testing.T) {
	f := &conversationFile{keptList[conversation]{path: filepath.Join(t.TempDir(), "conversations.json")}}
	tell := func(serve http.HandlerFunc, body string) {
		t.Helper()
		w := httptest.NewRecorder()
		serve(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if w.Code != http.StatusNoContent {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	want := func(want string) {
		t.Helper()
		w := httptest.NewRecorder()
		f.serve(w, nil)
		if got := strings.TrimSpace(w.Body.String()); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	one := func(host, dir, id, updated string) string {
		return fmt.Sprintf(`{"host":%q,"dir":%q,"id":%q,"title":"T","updated":%q}`, host, dir, id, updated)
	}
	list := func(of ...string) string { return "[" + strings.Join(of, ",") + "]" }

	want("[]")
	tell(f.serveListed, `{"host":"","conversations":`+list(one("", "~/a", "1", "x"), one("", "~/b", "2", "x"))+`}`)
	tell(f.serveListed, `{"host":"devbox","conversations":`+list(one("", "~/a", "3", "x"))+`}`)
	want(list(one("devbox", "~/a", "3", "x"), one("", "~/a", "1", "x"), one("", "~/b", "2", "x")))

	// A folder's are what was last listed there: 1 is gone from the agent.
	tell(f.serveListed, `{"host":"","dir":"~/a","conversations":`+list(one("", "~/a", "4", "x"))+`}`)
	want(list(one("", "~/a", "4", "x"), one("devbox", "~/a", "3", "x"), one("", "~/b", "2", "x")))

	// One that's taken out stays out, though it's listed, till it's gone on with.
	tell(f.serveRemove, `{"host":"","id":"4"}`)
	tell(f.serveListed, `{"host":"","dir":"~/a","conversations":`+list(one("", "~/a", "4", "x"))+`}`)
	want(list(one("devbox", "~/a", "3", "x"), one("", "~/b", "2", "x")))
	tell(f.serveListed, `{"host":"","dir":"~/a","conversations":`+list(one("", "~/a", "4", "y"))+`}`)
	want(list(one("", "~/a", "4", "y"), one("devbox", "~/a", "3", "x"), one("", "~/b", "2", "x")))

	// Many on one host push out none of another's.
	f.listed("", "", slices.Repeat([]conversation{{ID: "5"}}, maxConversations+5))
	if n := len(f.read()); n != maxConversations+1 {
		t.Errorf("%d kept", n)
	}
}
