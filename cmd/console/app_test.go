package main

import (
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/raggedy/console/internal/shell"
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

func TestWindowBoundsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "window.json")
	windowFile = func() string { return path }
	if _, ok := loadWindow(); ok {
		t.Fatal("bounds before any were saved")
	}
	want := Bounds{X: -1200, Y: 40, Width: 900, Height: 600} // on a screen to the left
	if err := saveWindow(want); err != nil {
		t.Fatal(err)
	}
	if got, ok := loadWindow(); !ok || got != want {
		t.Errorf("loaded %v, %v; want %v", got, ok, want)
	}
	if err := saveWindow(Bounds{Width: 1, Height: 1}); err == nil {
		t.Error("saved a 1x1 window")
	}
	if got, _ := loadWindow(); got != want {
		t.Errorf("unlikely bounds replaced the last: %v", got)
	}
	if want.String() != "-1200,40,900,600" {
		t.Errorf("in the URL: %s", want)
	}
}
