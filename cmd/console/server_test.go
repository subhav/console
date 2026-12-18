//go:build !windows

package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/raggedy/console/internal/shell"
)

// whenIdle waits for the first session, and then for a gap with none, which
// a reload (one closing, the next opening) isn't. A session lost without a
// goodbye is waited for longer.
func TestWhenIdle(t *testing.T) {
	o := openSessions{m: map[*shell.Session]bool{}}
	var idle atomic.Int32
	o.whenIdle(50*time.Millisecond, 50*time.Millisecond, time.Hour, func() { idle.Add(1) })
	a, b := &shell.Session{}, &shell.Session{}
	o.add(a)
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 0 {
		t.Fatal("idle with a session open")
	}
	o.goodbye()
	o.remove(a)
	o.add(b) // a reload
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 0 {
		t.Fatal("idle across a reload")
	}
	o.byeAt = time.Time{} // long ago
	o.remove(b)           // lost, as the computer sleeps
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 0 {
		t.Fatal("idle soon after a session was lost")
	}
	o.goodbye() // after the connection closed: the window went after all
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 1 {
		t.Fatalf("idle %d times after the last window said goodbye", idle.Load())
	}

	o = openSessions{m: map[*shell.Session]bool{}}
	idle.Store(0)
	o.whenIdle(50*time.Millisecond, time.Hour, time.Hour, func() { idle.Add(1) })
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 1 {
		t.Error("not idle with no session ever opened")
	}
}
