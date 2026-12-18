package launch

import (
	"testing"
	"time"
)

// Watched, the windows are idle if none connects at first, or then once
// there's a gap with none, which a reload (one closing, the next opening)
// isn't. A connection lost without a goodbye is waited for longer.
func TestWindowsIdle(t *testing.T) {
	isIdle := func(idle <-chan struct{}) bool {
		time.Sleep(100 * time.Millisecond)
		select {
		case <-idle:
			return true
		default:
			return false
		}
	}
	var o windows
	idle := o.watch(50*time.Millisecond, 50*time.Millisecond, time.Hour)
	o.add()
	if isIdle(idle) {
		t.Fatal("idle with a window open")
	}
	o.goodbye()
	o.remove()
	o.add() // a reload
	if isIdle(idle) {
		t.Fatal("idle across a reload")
	}
	o.byeAt = time.Time{} // long ago
	o.remove()            // lost, as the computer sleeps
	if isIdle(idle) {
		t.Fatal("idle soon after a window was lost")
	}
	o.goodbye() // after the connection closed: the window went after all
	if !isIdle(idle) {
		t.Fatal("not idle after the last window said goodbye")
	}

	var none windows
	if !isIdle(none.watch(50*time.Millisecond, time.Hour, time.Hour)) {
		t.Error("not idle with no window ever open")
	}
}
