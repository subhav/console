package app

import (
	"fmt"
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
			Console: func() (*remote, error) { return remoteConsole(c) },
			Args:    c.Args,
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
