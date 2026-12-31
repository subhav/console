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

func TestFolders(t *testing.T) {
	f := &folderFile{keptList[usedFolder]{path: filepath.Join(t.TempDir(), "config", "folders.json")}}
	tell := func(query, body string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		f.serveUse(w, httptest.NewRequest("POST", "/folders"+query, strings.NewReader(body)))
		if w.Code != status {
			t.Errorf("%s: %d %s, want %d", body, w.Code, w.Body, status)
		}
	}
	want := func(want ...usedFolder) {
		t.Helper()
		if got := f.read(); !slices.Equal(got, want) {
			t.Errorf("folders %v, want %v", got, want)
		}
	}
	want()
	for _, dir := range []string{"~/a", "~/b", "~/a"} {
		tell("", fmt.Sprintf(`{"host":"","dir":%q}`, dir), http.StatusNoContent)
	}
	tell("", `{"host":"devbox","dir":"~/a"}`, http.StatusNoContent)
	want(usedFolder{"devbox", "~/a"}, usedFolder{"", "~/a"}, usedFolder{"", "~/b"})
	tell("?forget", `{"host":"","dir":"~/a"}`, http.StatusNoContent)
	want(usedFolder{"devbox", "~/a"}, usedFolder{"", "~/b"})
	tell("", `{"host":"devbox"}`, http.StatusBadRequest)

	// Many on one host push out none of another's.
	for i := range maxUsed + 5 {
		f.use(usedFolder{"", fmt.Sprint("/", i)})
	}
	used := f.read()
	if len(used) != maxUsed+1 || used[0].Dir != "/54" || used[maxUsed] != (usedFolder{"devbox", "~/a"}) {
		t.Errorf("%d kept, from %v to %v", len(used), used[0], used[len(used)-1])
	}
}
