//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/raggedy/console/cmd/console/launch"
	"github.com/raggedy/console/cmd/console/server"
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
	testLaunch(t, t.TempDir(), launch.Config{})
}

// From Windows, in WSL: as wsl.exe -e and wslpath would run it, where the
// path beside the launcher is the console itself.
func TestLaunchWSL(t *testing.T) {
	dir := t.TempDir()
	args := filepath.Join(dir, "wsl-args")
	os.WriteFile(filepath.Join(dir, "wsl.exe"), []byte(`#!/bin/sh
echo "$@" > `+args+`
while [ "$1" != -e ]; do shift; done
shift
exec "$@"
`), 0o755)
	os.WriteFile(filepath.Join(dir, "wslpath"), []byte("#!/bin/sh\necho \"$2\"\n"), 0o755)
	testLaunch(t, dir, launch.Config{WSL: true, Distro: "Ubuntu"})
	data, _ := os.ReadFile(args)
	if !strings.HasPrefix(string(data), "-d Ubuntu --cd ~ -e sh -c ") {
		t.Errorf("wsl.exe %s", data)
	}
}

func testLaunch(t *testing.T, dir string, c launch.Config) {
	t.Setenv("CONSOLE_TEST_MAIN", "1")
	// A browser that says where it was sent.
	opened := filepath.Join(dir, "opened")
	os.WriteFile(filepath.Join(dir, "google-chrome"), []byte("#!/bin/sh\necho \"$1\" > "+opened+".tmp && mv "+opened+".tmp "+opened+"\n"), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	windowFile := filepath.Join(dir, "window.json")

	exited := make(chan int, 1)
	c.WindowFile = windowFile
	go func() { exited <- launch.Run(c) }()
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
	var hello server.Update
	if err := wsjson.Read(ctx, conn, &hello); err != nil || hello.Type != "hello" {
		t.Fatalf("%+v %v", hello, err)
	}
	place := launch.Bounds{X: 10, Y: 20, Width: 800, Height: 600}
	wsjson.Write(ctx, conn, server.Request{Type: "window", Window: &place})
	for i := 0; ; i++ {
		var b launch.Bounds
		if data, err := os.ReadFile(windowFile); err == nil && json.Unmarshal(data, &b) == nil && b == place {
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

// A server whose connection is lost (its launcher's ssh, say), with all of
// its stdin, stdout and stderr at once, still closes its sessions and
// removes their files on the way out.
func TestServerConnectionLost(t *testing.T) {
	tmp := t.TempDir()
	cmd := exec.Command(os.Args[0], "-serve", "-shell", "bash")
	cmd.Env = append(os.Environ(), "CONSOLE_TEST_MAIN=1", "TMPDIR="+tmp)
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var hs launch.Handshake
	if err := json.NewDecoder(stdout).Decode(&hs); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+hs.Addr+"/ws?token="+hs.Token, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	var hello server.Update
	if err := wsjson.Read(ctx, conn, &hello); err != nil || hello.Type != "hello" {
		t.Fatalf("%+v %v", hello, err)
	}
	if dirs, _ := filepath.Glob(filepath.Join(tmp, "console-*")); len(dirs) == 0 {
		t.Fatal("no session files")
	}
	stdout.Close()
	stderr.Close()
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Errorf("server: %v", err)
	}
	if dirs, _ := filepath.Glob(filepath.Join(tmp, "console-*")); len(dirs) != 0 {
		t.Errorf("left %v", dirs)
	}
}
