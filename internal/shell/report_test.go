package shell

import (
	"strings"
	"testing"
)

// What a program says it's doing is heard, on the full screen too, from its
// stderr, and however long it is; and it's told that it will be.
func TestReport(t *testing.T) {
	h := start(t, "bash")
	id := h.begin(`printf '\e[?1049h\e]7501;state=blocked:kind=auth\e\\'; printf '\e]7501;state=working:msg=` +
		strings.Repeat("YWFh", 300) + `\e\\' >&2; printf '\e[?1049l'`)
	auth := until(h, func(Report) bool { return true })
	long := until(h, func(Report) bool { return true })
	if auth.Report.State == "working" { // stdout and stderr come in either order
		auth, long = long, auth
	}
	if auth.Report.Kind != "auth" || auth.ID != id || long.ID != id || long.Report.Message != strings.Repeat("a", 900) {
		t.Errorf("%+v, %+v", auth, long)
	}
	h.exit(id)
	ask := h.run(`stty raw -echo; printf '\e[?1049h\e]7501;?\e\\\e[?1049l'; head -c 12 | od -c | head -1; stty sane`)
	if !strings.Contains(ask.stdout, "7   5   0   1") {
		t.Errorf("answered %q", ask.stdout)
	}
}
