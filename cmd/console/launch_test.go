//go:build !windows

package main

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// The test binary is the console too, when the launcher runs it as one.
func TestMain(m *testing.M) {
	if os.Getenv("CONSOLE_TEST_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// The launcher starts a server, opens a window for it with its token, keeps
// the place the window reports, and exits once the window has gone.
func TestLaunch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CONSOLE_TEST_MAIN", "1")
	// A browser that says where it was sent.
	opened := filepath.Join(dir, "opened")
	os.WriteFile(filepath.Join(dir, "google-chrome"), []byte("#!/bin/sh\necho \"$1\" > "+opened+".tmp && mv "+opened+".tmp "+opened+"\n"), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	windowFile = func() string { return filepath.Join(dir, "window.json") }

	exited := make(chan int, 1)
	go func() { exited <- launch() }()
	var link string
	for i := 0; link == ""; i++ {
		if i == 100 {
			t.Fatal("no window opened")
		}
		time.Sleep(50 * time.Millisecond)
		data, _ := os.ReadFile(opened)
		link = strings.TrimSpace(strings.TrimPrefix(string(data), "--app="))
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	frag, _ := url.ParseQuery(u.Fragment)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+u.Host+"/ws?token="+frag.Get("token"), &websocket.DialOptions{HTTPHeader: map[string][]string{"Origin": {"http://" + u.Host}}})
	if err != nil {
		t.Fatal(err)
	}
	var hello Update
	if err := wsjson.Read(ctx, conn, &hello); err != nil || hello.Type != "hello" {
		t.Fatalf("%+v %v", hello, err)
	}
	place := Bounds{X: 10, Y: 20, Width: 800, Height: 600}
	wsjson.Write(ctx, conn, Request{Type: "window", Window: &place})
	for i := 0; ; i++ {
		if b, ok := loadWindow(); ok && b == place {
			break
		}
		if i == 100 {
			t.Fatal("the window's place wasn't kept")
		}
		time.Sleep(50 * time.Millisecond)
	}
	// The window goes, saying goodbye, and so does the launcher.
	if _, err := http.Post("http://"+u.Host+"/bye?token="+frag.Get("token"), "", nil); err != nil {
		t.Fatal(err)
	}
	conn.Close(websocket.StatusNormalClosure, "")
	select {
	case code := <-exited:
		if code != 0 {
			t.Errorf("exited %d", code)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the launcher didn't exit with its window")
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{
		"console":          "console",
		"-dir=/home/a b":   `'-dir=/home/a b'`,
		"it's":             `'it'\''s'`,
		"":                 "''",
		"unix:/tmp/c.sock": "unix:/tmp/c.sock",
	} {
		if got := shellQuote(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}
