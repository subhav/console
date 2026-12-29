package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// Pages name the host to run sessions on (?host=): "" for where the app was
// asked to run them, thisHost, or a host to reach over ssh.
const thisHost = "."

// hosts has a relay for each host pages ask for.
type hosts struct {
	config   Config
	settings *settingsFile
	shown    shown // by the app's own windows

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
			Console: func() (*remote, error) { return remoteConsole(c) },
			Args:    c.Args,
			Usual:   func() forSessions { return h.settings.app().forSessions.but(c) },
			Keeps:   func() bool { return h.settings.app().keeps(c.SSH != "") },
		}
		if h.relays == nil {
			h.relays = map[string]*Relay{}
		}
		h.relays[host] = r
	}
	return r, nil
}

// but is without what this app's flags say, which are over the settings.
func (s forSessions) but(c Config) forSessions {
	for _, arg := range c.Args {
		switch {
		case strings.HasPrefix(arg, "-dir="):
			s.Folder = ""
		case strings.HasPrefix(arg, "-shell="):
			s.Shell = ""
		}
	}
	return s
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

// Sessions lists the sessions running where the relay's do, and the shells that
// others could run, as the host does: as JSON.
func (r *Relay) Sessions() ([]byte, error) {
	h, s, err := r.ask(map[string]any{"type": "sessions", "usual": r.usual()})
	if err != nil {
		return nil, err
	}
	s.end()
	h.release()
	var list struct {
		Sessions json.RawMessage
		Message  string // or why not
	}
	json.Unmarshal(s.first, &list)
	if list.Sessions == nil {
		return nil, fmt.Errorf("the sessions there can't be listed: %s", list.Message)
	}
	return s.first, nil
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
