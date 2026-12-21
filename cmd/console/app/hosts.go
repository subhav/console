package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Pages name the host to run sessions on (?host=): "" for where the app was
// asked to run them, thisHost, or a host to reach over ssh.
const thisHost = "."

// hosts has a relay for each host pages ask for.
type hosts struct {
	config Config

	mu     sync.Mutex
	relays map[string]*Relay
}

// relay is the relay to host.
func (h *hosts) relay(host string) (*Relay, error) {
	c := h.config
	switch {
	case host == c.SSH || host == thisHost && c.SSH == "":
		host = ""
	case host == "":
	case host == thisHost:
		// Its flags for shells were for the other host's.
		c.SSH, c.SSHConsole, c.Args = "", "", nil
	case strings.HasPrefix(host, "-") || strings.ContainsAny(host, " \t\r\n"):
		// Which ssh would take for an option.
		return nil, fmt.Errorf("%q isn't a host", host)
	default:
		c.SSH, c.SSHConsole, c.Args = host, "", nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.relays[host]
	if r == nil {
		r = &Relay{
			Prepare: func() (Command, string, error) { return sessionCommand(c) },
			Args:    c.Args,
			Origins: []string{nativeOrigin},
		}
		if h.relays == nil {
			h.relays = map[string]*Relay{}
		}
		h.relays[host] = r
	}
	return r, nil
}

// close closes them all, as the app exits.
func (h *hosts) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	var wg sync.WaitGroup
	for _, r := range h.relays {
		wg.Go(r.Close)
	}
	wg.Wait()
}

// serveSessions serves the sessions running on a host, as console sessions
// -json lists them.
func (h *hosts) serveSessions(w http.ResponseWriter, req *http.Request) {
	r, err := h.relay(req.URL.Query().Get("host"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	list, err := r.Sessions()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(list)
}

// Sessions lists the sessions running where the relay's do, as JSON.
func (r *Relay) Sessions() ([]byte, error) {
	command, _, err := r.command()
	if err != nil {
		return nil, err
	}
	var said tail
	cmd := command("sessions", "-json")
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("the sessions there can't be listed%s", said.String())
	}
	// Over ssh, a host's startup files may say things first.
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, "[") && json.Valid([]byte(line)) {
			return []byte(line), nil
		}
	}
	return nil, errors.New("the sessions there can't be listed")
}

// A place is somewhere to run sessions, for a page to offer.
type place struct {
	Host string `json:"host"` // as pages name it
	Name string `json:"name"`
}

// serveHosts serves the places to run sessions that are known, for a page
// whose own run on ?host=: this machine (or WSL, on Windows), unless that's
// where they do, and the hosts ~/.ssh/config names.
func (h *hosts) serveHosts(w http.ResponseWriter, req *http.Request) {
	places := []place{}
	at := req.URL.Query().Get("host")
	if local := h.config; at != thisHost && (at != "" || local.SSH != "") {
		local.SSH = ""
		places = append(places, place{Host: thisHost, Name: target(local)})
	}
	home, _ := os.UserHomeDir()
	if f, err := os.Open(filepath.Join(home, ".ssh", "config")); err == nil {
		defer f.Close()
		for _, name := range sshHosts(bufio.NewScanner(f)) {
			places = append(places, place{Host: name, Name: name})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(places)
}

// sshHosts are the hosts an ssh config names, not its patterns.
func sshHosts(config *bufio.Scanner) []string {
	var names []string
	seen := map[string]bool{}
	for config.Scan() {
		words := strings.Fields(strings.Replace(config.Text(), "=", " ", 1))
		if len(words) == 0 || !strings.EqualFold(words[0], "host") {
			continue
		}
		for _, name := range words[1:] {
			name = strings.Trim(name, `"`)
			if strings.HasPrefix(name, "#") {
				break
			}
			if name != "" && !strings.ContainsAny(name, "*?!") && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// pageFor is what to launch another window's page with: launch, and what
// the page that asks for it says (asked, a query): the host, and what to
// call it (to), and the directory to start in, or the session to attach to.
// The accent color, if launch has it, is as it is now.
func pageFor(launch url.Values, asked string) url.Values {
	page := url.Values{}
	for name, value := range launch {
		page[name] = value
	}
	q, _ := url.ParseQuery(asked)
	for _, name := range []string{"host", "to", "dir", "session"} {
		if q.Has(name) {
			page.Set(name, q.Get(name))
		}
	}
	if page.Has("accent") {
		page.Set("accent", accentColor())
	}
	return page
}
