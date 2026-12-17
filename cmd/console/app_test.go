package main

import (
	"errors"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/raggedy/console/internal/bash"
)

func TestAppCommand(t *testing.T) {
	const url = "http://127.0.0.1:1/#token=x"
	none := func(string) bool { return false }
	notFound := func(string) (string, error) { return "", errors.New("not found") }
	only := func(path string) func(string) bool { return func(p string) bool { return p == path } }

	// On WSL, Windows' Edge, and with no Chromium browser, Windows' default.
	edge := "/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
	if got := appCommand(url, true, only(edge), notFound).Args; !slices.Equal(got, []string{edge, "--app=" + url}) {
		t.Errorf("WSL: %q", got)
	}
	if got := appCommand(url, true, none, notFound).Args; !slices.Equal(got, []string{"explorer.exe", url}) {
		t.Errorf("WSL without Edge or Chrome: %q", got)
	}
	if runtime.GOOS != "linux" {
		return
	}
	chromium := func(name string) (string, error) {
		if name == "chromium" {
			return "/usr/bin/chromium", nil
		}
		return "", errors.New("not found")
	}
	if got := appCommand(url, false, none, chromium).Args; !slices.Equal(got, []string{"/usr/bin/chromium", "--app=" + url}) {
		t.Errorf("Linux: %q", got)
	}
	if got := appCommand(url, false, none, notFound).Args; !slices.Equal(got, []string{"xdg-open", url}) {
		t.Errorf("Linux without a Chromium browser: %q", got)
	}
}

// whenIdle waits for the first session, and then for a gap with none, which
// a reload (one closing, the next opening) isn't.
func TestWhenIdle(t *testing.T) {
	o := openSessions{m: map[*bash.Session]bool{}}
	var idle atomic.Int32
	o.whenIdle(50*time.Millisecond, 50*time.Millisecond, func() { idle.Add(1) })
	a, b := &bash.Session{}, &bash.Session{}
	o.add(a)
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 0 {
		t.Fatal("idle with a session open")
	}
	o.remove(a)
	o.add(b) // a reload
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 0 {
		t.Fatal("idle across a reload")
	}
	o.remove(b)
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 1 {
		t.Fatalf("idle %d times after the last session closed", idle.Load())
	}

	o = openSessions{m: map[*bash.Session]bool{}}
	idle.Store(0)
	o.whenIdle(50*time.Millisecond, time.Hour, func() { idle.Add(1) })
	time.Sleep(100 * time.Millisecond)
	if idle.Load() != 1 {
		t.Error("not idle with no session ever opened")
	}
}
