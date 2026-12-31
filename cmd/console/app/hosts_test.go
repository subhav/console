package app

import (
	"bufio"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSSHHosts(t *testing.T) {
	config := `
# Host commented
Host devbox
  HostName devbox.example.com
host = build "quoted" *.internal !not
Host devbox other # Host said
Match host nope
`
	got := sshHosts(bufio.NewScanner(strings.NewReader(config)))
	if want := []string{"devbox", "build", "quoted", "other"}; !slices.Equal(got, want) {
		t.Errorf("hosts %q, want %q", got, want)
	}
}

// Each host has one relay, however pages name it.
func TestHosts(t *testing.T) {
	relay := func(h *hosts, host string) *Relay {
		r, err := h.relay(host)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	h := &hosts{config: Config{SSH: "devbox", Args: []string{"-dir=/srv"}}}
	if relay(h, "") != relay(h, "devbox") {
		t.Error("two relays to where the app runs sessions")
	}
	if here := relay(h, thisHost); here == relay(h, "") || here.Args != nil {
		t.Errorf("this machine's relay has args %q", here.Args)
	}
	h = &hosts{}
	if relay(h, "") != relay(h, thisHost) {
		t.Error("two relays to this machine")
	}
	for _, bad := range []string{"-oProxyCommand=x", "a b", "wsl:Gone"} {
		if _, err := h.relay(bad); err == nil {
			t.Errorf("%q is a host", bad)
		}
	}
}

// Each WSL distribution is a host of its own, and is offered but where it is.
func TestDistros(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // with no ~/.ssh/config
	h := &hosts{config: Config{WSL: true, Distro: "Debian"}, distros: []string{"Debian", "Ubuntu-24.04"}}
	here, err := h.relay("")
	if err != nil {
		t.Fatal(err)
	}
	if named, _ := h.relay("wsl:Debian"); named != here {
		t.Error("two relays to the one distribution")
	}
	if other, err := h.relay("wsl:Ubuntu-24.04"); err != nil || other == here || other.Remote {
		t.Errorf("another distribution's relay: %v, %v", other, err)
	}
	const debian, ubuntu = `{"host":".","name":"Debian","wsl":true}`, `{"host":"wsl:Ubuntu-24.04","name":"Ubuntu-24.04","wsl":true}`
	for at, want := range map[string]string{"": ubuntu, ".": ubuntu, "wsl:Ubuntu-24.04": debian, "devbox": debian + "," + ubuntu} {
		w := httptest.NewRecorder()
		h.serveHosts(w, httptest.NewRequest("GET", "/hosts?host="+at, nil))
		if got := strings.TrimSpace(w.Body.String()); got != "["+want+"]" {
			t.Errorf("at %q, offered %s, want [%s]", at, got, want)
		}
	}
}

// They're asked for over the connection there is.
func TestSessions(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	r := relayTo(&remote{run: fakeHost(started)})
	defer r.Close()
	for range 2 {
		if got, err := r.Sessions(); err != nil || !strings.Contains(string(got), `"sessions":[{"id":"a"}]`) {
			t.Errorf("sessions %s, %v", got, err)
		}
	}
	if n := len(lines(t, started)); n != 1 {
		t.Errorf("%d connections, want 1", n)
	}
}
