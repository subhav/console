package app

import (
	"bufio"
	"bytes"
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
			Origins: nativeOrigins,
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

// Sessions lists the sessions running where the relay's do, as JSON.
func (r *Relay) Sessions() ([]byte, error) {
	// Connected, the console is there.
	if _, _, err := r.connection(); err != nil {
		return nil, err
	}
	var said tail
	r.connecting.Lock()
	console := *r.console
	r.connecting.Unlock()
	var list []byte
	err := console.output([]string{"sessions", "-json"}, &said, func(line []byte) {
		// Over ssh, a host's startup files may say things first.
		if line = bytes.TrimSpace(line); bytes.HasPrefix(line, []byte("[")) && json.Valid(line) {
			list = line
		}
	})
	if err != nil || list == nil {
		return nil, fmt.Errorf("the sessions there can't be listed%s", said.String())
	}
	return list, nil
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
