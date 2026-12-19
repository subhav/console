package app

import (
	"sync"
	"time"
)

// How long the app waits for a browser's window to connect; after the
// last window closes, for another (a reload) before it exits; and after it
// loses the last without a goodbye, for it to connect again, as a window
// does only while it has no shell yet, retrying at most 15s apart. A
// window whose shell was lost with its connection, as the computer slept,
// doesn't: it says the session has ended.
const (
	windowFirst = time.Minute
	windowAfter = 3 * time.Second
	windowLost  = time.Minute
)

// windows counts a browser's windows, by their connections, to exit once
// none is open: see watch.
type windows struct {
	mu    sync.Mutex
	open  int
	idle  chan struct{} // closed once idle; nil until watch
	after time.Duration // after a goodbye
	lost  time.Duration // after a connection lost without one
	timer *time.Timer
	byeAt time.Time // the last goodbye
}

// A goodbye explains a connection that closes within this of it.
const byeFresh = 10 * time.Second

// watch returns a channel closed if no window connects within first, or once
// none has been connected for after, after a goodbye, or for lost, after a
// connection closed without one: lost, as the computer slept, and to come
// back.
func (o *windows) watch(first, after, lost time.Duration) <-chan struct{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.idle, o.after, o.lost = make(chan struct{}), after, lost
	if o.open == 0 {
		o.startIdle(first)
	}
	return o.idle
}

func (o *windows) add() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.open++
	if o.timer != nil {
		o.timer.Stop()
	}
}

func (o *windows) remove() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.open--
	if o.idle != nil && o.open == 0 {
		if time.Since(o.byeAt) < byeFresh {
			o.byeAt = time.Time{} // it explains this connection, not the next
			o.startIdle(o.after)
		} else {
			o.startIdle(o.lost)
		}
	}
}

// goodbye records that a window went on purpose (closed, reloaded): the
// connection that closes with it wasn't lost, so not waited for. It may
// come just before that or just after.
func (o *windows) goodbye() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.byeAt = time.Now()
	if o.idle != nil && o.open == 0 {
		o.startIdle(o.after)
	}
}

// startIdle closes o.idle after d, if no window is open then. o.mu is held.
func (o *windows) startIdle(d time.Duration) {
	if o.timer != nil {
		o.timer.Stop()
	}
	o.timer = time.AfterFunc(d, func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.open == 0 {
			select {
			case <-o.idle:
			default:
				close(o.idle)
			}
		}
	})
}
