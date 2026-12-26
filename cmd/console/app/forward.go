// Ports of a host's that are this machine's too, so that what a program there
// serves on its localhost opens in a browser here.

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// forwards are the ports forwarded from a relay's host, by their numbers
// there. Each connection to one is a stream of the host's connection, beside
// the sessions'. They last till the host has had no session for a while, so
// through one connection's loss to the next.
type forwards struct {
	mu    sync.Mutex
	ports map[int]*forward
}

type forward struct {
	Port
	on []net.Listener

	mu    sync.Mutex
	conns map[net.Conn]bool // nil once it's closed
}

// A Port is one forwarded, as pages are told of it.
type Port struct {
	There int  `json:"there"`
	Here  int  `json:"here"`          // the same, unless that was taken
	New   bool `json:"new,omitempty"` // by being asked for now
}

// Forward forwards a port of the host's, if it isn't already. Something must
// be listening there: so if the host is this machine after all, by another
// name, the port is taken, and doesn't lead back to itself.
func (r *Relay) Forward(port int) (Port, error) {
	s, err := r.askOf("listening", port)
	if err != nil {
		return Port{}, err
	}
	s.bye()
	go s.end()

	r.forwards.mu.Lock()
	defer r.forwards.mu.Unlock()
	if f := r.forwards.ports[port]; f != nil {
		return f.Port, nil
	}
	on, err := listenHere(port)
	if err != nil {
		return Port{}, err
	}
	f := &forward{Port: Port{There: port, Here: on[0].Addr().(*net.TCPAddr).Port}, on: on, conns: map[net.Conn]bool{}}
	for _, ln := range on {
		go f.serve(sameUser(ln), r)
	}
	if r.forwards.ports == nil {
		r.forwards.ports = map[int]*forward{}
	}
	r.forwards.ports[port] = f
	log.Printf("port %d there is %d here", port, f.Here)
	return Port{There: port, Here: f.Here, New: true}, nil
}

// askOf asks the host of a port: whether anything is "listening", or to
// "connect" to it, with what's left of the stream.
func (r *Relay) askOf(what string, port int) (*session, error) {
	// Only while there's a connection: a page left open in a browser, which
	// asks again and again, isn't to have ssh log in for it.
	c := r.connected()
	if c == nil {
		return nil, errLost
	}
	s, err := c.open(map[string]any{"type": what, "port": port})
	if err != nil {
		return nil, err
	}
	var is struct{ Type, Message string }
	if json.Unmarshal(s.first, &is); is.Type != what {
		s.bye()
		go s.end()
		return nil, errors.New(is.Message)
	}
	return s, nil
}

// listenHere listens on a port of this machine's, for its own programs, or if
// that's taken, on any other. A browser has localhost be either of its
// addresses, so it's on both, if there are both.
func listenHere(port int) ([]net.Listener, error) {
	addresses := []string{"127.0.0.1"}
	if ln, err := net.Listen("tcp", "[::1]:0"); err == nil {
		ln.Close()
		addresses = append(addresses, "::1")
	}
	listen := func(port int) (on []net.Listener, err error) {
		for _, a := range addresses {
			ln, err := net.Listen("tcp", net.JoinHostPort(a, strconv.Itoa(port)))
			if err != nil {
				for _, ln := range on {
					ln.Close()
				}
				return nil, err
			}
			on = append(on, ln)
			port = ln.Addr().(*net.TCPAddr).Port
		}
		return on, nil
	}
	// Windows and macOS let one listen on an address when another has the
	// port on all, and it would have the other's connections.
	taken := slices.ContainsFunc(addresses, func(a string) bool {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(a, strconv.Itoa(port)), 200*time.Millisecond)
		if err == nil {
			conn.Close()
		}
		return err == nil
	})
	if !taken {
		if on, err := listen(port); err == nil {
			return on, nil
		}
	}
	// One that's free at one address may not be at the other.
	var on []net.Listener
	var err error
	for range 5 {
		if on, err = listen(0); err == nil {
			break
		}
	}
	return on, err
}

// serve carries each connection to the host, till the listener is closed.
func (f *forward) serve(ln net.Listener, r *Relay) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			if !f.add(conn) {
				return
			}
			defer f.remove(conn)
			s, err := r.askOf("connect", f.There)
			if err != nil {
				log.Printf("port %d: %v", f.There, err)
				return
			}
			go func() {
				io.Copy(s.stream, conn)
				s.stream.Close() // it has no more to say, but may still listen
			}()
			if _, err := io.Copy(conn, s.out); err == nil {
				conn.(*net.TCPConn).CloseWrite()
			}
			s.end()
		}()
	}
}

func (f *forward) add(conn net.Conn) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conns == nil {
		return false
	}
	f.conns[conn] = true
	return true
}

func (f *forward) remove(conn net.Conn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.conns, conn)
}

// close stops it, and what's connected through it.
func (f *forward) close() {
	for _, ln := range f.on {
		ln.Close()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for conn := range f.conns {
		conn.Close()
	}
	f.conns = nil
}

// stop stops forwarding a port.
func (fs *forwards) stop(port int) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if f := fs.ports[port]; f != nil {
		f.close()
		delete(fs.ports, port)
	}
}

func (fs *forwards) stopAll() {
	for _, p := range fs.list() {
		fs.stop(p.There)
	}
}

// list is those there are, by number.
func (fs *forwards) list() []Port {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	all := []Port{}
	for _, port := range slices.Sorted(maps.Keys(fs.ports)) {
		all = append(all, fs.ports[port].Port)
	}
	return all
}

// servePorts serves the ports forwarded from a host (?host=).
func (h *hosts) servePorts(w http.ResponseWriter, req *http.Request) {
	r, err := h.relay(req.URL.Query().Get("host"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(r.forwards.list())
}

// serveForward forwards the port that a page asks for from a host, or with
// ?stop, stops that.
func (h *hosts) serveForward(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	r, err := h.relay(q.Get("host"))
	port, notPort := strconv.ParseUint(body(req), 10, 16)
	if err = errors.Join(err, notPort); err != nil || port == 0 {
		http.Error(w, fmt.Sprintf("no port to forward: %v", err), http.StatusBadRequest)
		return
	}
	if q.Has("stop") {
		r.forwards.stop(int(port))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	f, err := r.Forward(int(port))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(f)
}
