//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/raggedy/console/cmd/console/app"
	"github.com/raggedy/console/cmd/console/session"
)

// The test binary is the console too, when the app runs it as one.
func TestMain(m *testing.M) {
	if os.Getenv("CONSOLE_TEST_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// The app opens a window, relays a session to its page, and exits once the
// window has gone.
func TestApp(t *testing.T) {
	testApp(t, t.TempDir(), app.Config{})
}

// From Windows, in WSL: as wsl.exe -e and wslpath would run it, where the
// path beside the app is the console itself.
func TestAppWSL(t *testing.T) {
	dir := t.TempDir()
	args := filepath.Join(dir, "wsl-args")
	os.WriteFile(filepath.Join(dir, "wsl.exe"), []byte(`#!/bin/sh
echo "$@" > `+args+`
while [ "$1" != -e ]; do shift; done
shift
exec "$@"
`), 0o755)
	os.WriteFile(filepath.Join(dir, "wslpath"), []byte("#!/bin/sh\necho \"$2\"\n"), 0o755)
	testApp(t, dir, app.Config{WSL: true, Distro: "Ubuntu"})
	data, _ := os.ReadFile(args)
	if !strings.HasPrefix(string(data), "-d Ubuntu --cd ~ -e sh -c ") {
		t.Errorf("wsl.exe %s", data)
	}
}

func testApp(t *testing.T, dir string, c app.Config) {
	t.Setenv("CONSOLE_TEST_MAIN", "1")
	// A browser that says where it was sent.
	opened := filepath.Join(dir, "opened")
	os.WriteFile(filepath.Join(dir, "google-chrome"), []byte("#!/bin/sh\necho \"$1\" > "+opened+".tmp && mv "+opened+".tmp "+opened+"\n"), 0o755)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "")
	t.Setenv("DISPLAY", ":0")

	exited := make(chan int, 1)
	c.Addr = "127.0.0.1:0"
	c.Client = fstest.MapFS{"index.html": {Data: []byte("the client")}}
	c.Args = []string{"-shell=bash", "-dir=" + dir}
	go func() { exited <- app.Run(c) }()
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
	token := frag.Get("token")
	if res, err := http.Get("http://" + u.Host + "/"); err != nil || res.StatusCode != 200 {
		t.Fatalf("the page: %v %v", res, err)
	}

	// A session, relayed.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+u.Host+"/ws?token="+token, &websocket.DialOptions{HTTPHeader: map[string][]string{"Origin": {"http://" + u.Host}}})
	if err != nil {
		t.Fatal(err)
	}
	var hello session.Update
	if err := wsjson.Read(ctx, conn, &hello); err != nil || hello.Type != "hello" || hello.Version != session.Version {
		t.Fatalf("%+v %v", hello, err)
	}
	wsjson.Write(ctx, conn, session.Request{Type: "run", ID: 1, Command: "echo hi"})
	for {
		var u session.Update
		if err := wsjson.Read(ctx, conn, &u); err != nil {
			t.Fatal(err)
		}
		if (u.Type == "lines" || u.Type == "live") && len(u.Content) > 0 && u.Content[0].Text() == "hi" {
			break
		}
	}

	// The window goes, saying goodbye, and so does the app.
	if _, err := http.Post("http://"+u.Host+"/bye?token="+token, "", nil); err != nil {
		t.Fatal(err)
	}
	conn.Close(websocket.StatusNormalClosure, "")
	select {
	case code := <-exited:
		if code != 0 {
			t.Errorf("exited %d", code)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the app didn't exit with its window")
	}
}

// A session ends with its shell, saying so.
func TestSession(t *testing.T) {
	cmd := exec.Command(os.Args[0], "server", "-shell", "bash")
	cmd.Env = append(os.Environ(), "CONSOLE_TEST_MAIN=1")
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	updates := json.NewDecoder(stdout)
	next := func(want string) session.Update {
		t.Helper()
		for {
			var u session.Update
			if err := updates.Decode(&u); err != nil {
				t.Fatalf("waiting for %s: %v", want, err)
			}
			if u.Type == want {
				return u
			}
		}
	}
	next("hello")
	io.WriteString(stdin, "not JSON\n")
	next("error")
	io.WriteString(stdin, `{"type":"run","id":1,"command":"echo hi"}`+"\n")
	if u := next("lines"); len(u.Content) != 1 || u.Content[0].Text() != "hi" {
		t.Errorf("lines %+v", u.Content)
	}
	next("exit")
	io.WriteString(stdin, `{"type":"run","id":2,"command":"exit 3"}`+"\n")
	if u := next("closed"); *u.Code != 3 {
		t.Errorf("closed %d", *u.Code)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("server: %v", err)
	}
}

// A session whose connection is lost (its app's ssh, say), with all of
// its stdin, stdout and stderr at once, still closes and removes its files
// on the way out.
func TestSessionConnectionLost(t *testing.T) {
	tmp := t.TempDir()
	cmd := exec.Command(os.Args[0], "server", "-shell", "bash")
	cmd.Env = append(os.Environ(), "CONSOLE_TEST_MAIN=1", "TMPDIR="+tmp)
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var hello session.Update
	if err := json.NewDecoder(stdout).Decode(&hello); err != nil || hello.Type != "hello" {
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
