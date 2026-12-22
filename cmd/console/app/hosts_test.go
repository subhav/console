package app

import (
	"bufio"
	"net/url"
	"os/exec"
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
	for _, bad := range []string{"-oProxyCommand=x", "a b"} {
		if _, err := h.relay(bad); err == nil {
			t.Errorf("%q is a host", bad)
		}
	}
}

func TestSessions(t *testing.T) {
	host := fakeHost("")
	r := &Relay{Console: func() (*remote, error) {
		return &remote{run: func(args ...string) *exec.Cmd {
			if args[0] == "server" {
				return host()
			}
			return exec.Command("sh", "-c", `echo Welcome; echo '[{"id":"a"}]'`)
		}}, nil
	}}
	defer r.Close()
	if got, err := r.Sessions(); err != nil || strings.TrimSpace(string(got)) != `[{"id":"a"}]` {
		t.Errorf("sessions %s, %v", got, err)
	}
}

func TestPageFor(t *testing.T) {
	launch := url.Values{"token": {"t"}, "to": {"devbox"}}
	got := pageFor(launch, "dir=%2Fa+b&token=other").Encode()
	if want := "dir=%2Fa+b&to=devbox&token=t"; got != want {
		t.Errorf("page %s, want %s", got, want)
	}
	if got := pageFor(launch, "host=.&to=").Encode(); got != "host=.&to=&token=t" {
		t.Errorf("page %s", got)
	}
	if len(launch) != 2 {
		t.Errorf("launch changed: %v", launch)
	}
}
