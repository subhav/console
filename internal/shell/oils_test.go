//go:build unix

package shell

import (
	"testing"
	"time"
)

// ^C as commands end, and many of them, leaves the shell running: osh exits
// if it gets one while it waits for what's next.
func TestOilsInterruptAnytime(t *testing.T) {
	h := start(t, "osh")
	for range 300 {
		id := h.begin("true")
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 5 {
				h.s.Interrupt(id)
				time.Sleep(time.Duration(id%10) * 20 * time.Microsecond)
			}
		}()
		h.exit(id)
		<-done
	}
	h.alive()
}
