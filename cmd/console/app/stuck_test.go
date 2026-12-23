//go:build !nowails && (windows || (purego && (linux || darwin)))

package app

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"
)

func TestWatchThread(t *testing.T) {
	var said bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&said)
	work := make(chan func())
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		watchThread(func(f func()) { work <- f }, time.Millisecond, 300*time.Millisecond, stop)
		close(stopped)
	}()
	for range 3 {
		(<-work)()
	}
	stuckHere(500 * time.Millisecond)
	(<-work)()
	(<-work)() // it has said so by now
	close(stop)
	<-stopped
	if s := said.String(); strings.Count(s, "hasn't responded") != 1 || !strings.Contains(s, "stuckHere") || !strings.Contains(s, "responds again") {
		t.Errorf("said %q", s)
	}
}

func stuckHere(d time.Duration) { time.Sleep(d) }
