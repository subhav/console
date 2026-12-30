package server

import (
	"bufio"
	"cmp"
	"encoding/json"
	"io"
	"maps"
	"net"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

// watchers are told that something changed: not what, or how often.
type watchers struct {
	mu  sync.Mutex
	all map[chan struct{}]bool
}

// add adds one, till stop.
func (w *watchers) add() (changed <-chan struct{}, stop func()) {
	c := make(chan struct{}, 1)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.all == nil {
		w.all = map[chan struct{}]bool{}
	}
	w.all[c] = true
	return c, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(w.all, c)
	}
}

func (w *watchers) changed() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for c := range w.all {
		select {
		case c <- struct{}{}:
		default: // it's yet to hear of the last
		}
	}
}

// lookEvery is how often a watch looks for new sessions, which another server
// may have started.
const lookEvery = 2 * time.Second

// watch follows the sessions with sockets in dir, and tells of them all, each
// time that changes, till gone is closed.
func watch(dir string, gone <-chan struct{}, tell func([]Info)) {
	f := &follower{infos: map[string]Info{}, conns: map[string]net.Conn{}}
	defer f.close()
	changed, stop := f.changes.add()
	defer stop()
	look := time.NewTicker(lookEvery)
	defer look.Stop()
	f.look(dir)
	tell(f.all())
	for {
		select {
		case <-gone:
			return
		case <-look.C:
			f.look(dir)
		case <-changed:
			tell(f.all())
		}
	}
}

// A follower has a connection to each session, which says what it's doing as
// that changes.
type follower struct {
	changes watchers

	mu     sync.Mutex
	infos  map[string]Info
	conns  map[string]net.Conn
	closed bool
}

func (f *follower) all() []Info {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.SortedFunc(maps.Values(f.infos), func(a, b Info) int {
		return cmp.Or(cmp.Compare(a.Started, b.Started), strings.Compare(a.ID, b.ID))
	})
}

// look follows the sessions in dir that it doesn't yet, and waits for each to
// say what it's doing.
func (f *follower) look(dir string) {
	socks, _ := filepath.Glob(filepath.Join(dir, "*.sock"))
	var asked sync.WaitGroup
	for _, sock := range socks {
		id := strings.TrimSuffix(filepath.Base(sock), ".sock")
		f.mu.Lock()
		followed := f.conns[id] != nil
		f.mu.Unlock()
		if !followed {
			asked.Go(func() { f.follow(id) })
		}
	}
	asked.Wait()
}

// follow follows one, if it's there.
func (f *follower) follow(id string) {
	conn, err := dial(id)
	if err != nil {
		f.set(id, nil, nil)
		return
	}
	io.WriteString(conn, message("watch"))
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	in := bufio.NewReader(conn)
	var i Info
	if line, err := in.ReadBytes('\n'); err != nil || json.Unmarshal(line, &i) != nil {
		// It's an older one, that can't be watched: it's asked at each look.
		conn.Close()
		if conn, err = dial(id); err == nil {
			i, err = info(conn)
		}
		if err != nil {
			f.set(id, nil, nil)
		} else {
			f.set(id, &i, nil)
		}
		return
	}
	conn.SetReadDeadline(time.Time{})
	f.set(id, &i, conn)
	go func() {
		defer conn.Close()
		for {
			line, err := in.ReadBytes('\n')
			var i Info
			if err != nil || json.Unmarshal(line, &i) != nil {
				f.set(id, nil, nil)
				return
			}
			f.set(id, &i, conn)
		}
	}()
}

// set is what a session's doing, or nil once it's gone, and the connection
// that says so, if it goes on to.
func (f *follower) set(id string, i *Info, conn net.Conn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	was, had := f.infos[id]
	if i == nil {
		delete(f.infos, id)
	} else {
		f.infos[id] = *i
	}
	if conn == nil {
		delete(f.conns, id)
	} else if f.conns[id] = conn; f.closed {
		conn.Close()
	}
	if had != (i != nil) || had && !reflect.DeepEqual(was, *i) {
		f.changes.changed()
	}
}

func (f *follower) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	for _, conn := range f.conns {
		conn.Close()
	}
}
