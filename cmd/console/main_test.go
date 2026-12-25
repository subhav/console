//go:build !windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/raggedy/console/cmd/console/app"
	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/lines"
)

// update is any update, as the tests read them.
type update struct {
	Type     string
	Version  int
	Session  string
	Attached bool
	Command  string
	Code     *int
	Content  []lines.Line
}

// The test binary is the console too, when the app runs it as one.
func TestMain(m *testing.M) {
	if os.Getenv("CONSOLE_TEST_MAIN") == "1" {
		main()
		return
	}
	// Sessions' sockets go in a folder of the tests' own, and sessions
	// left running end with them.
	dir, err := os.MkdirTemp("", "runtime")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_RUNTIME_DIR", dir)
	code := m.Run()
	socks, _ := filepath.Glob(filepath.Join(dir, "raggedy-console", "*.sock"))
	for _, sock := range socks {
		kill := exec.Command(os.Args[0], "sessions", "-kill", strings.TrimSuffix(filepath.Base(sock), ".sock"))
		kill.Env = append(os.Environ(), "CONSOLE_TEST_MAIN=1")
		kill.Run()
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

// The app opens a window, relays a session to its page, and exits once the
// window has gone.
func TestApp(t *testing.T) {
	needBrowser(t)
	testApp(t, t.TempDir(), app.Config{})
}

// From Windows, in WSL: as wsl.exe -e and wslpath would run it, where the
// path beside the app is the console itself.
func TestAppWSL(t *testing.T) {
	needBrowser(t)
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
	if !strings.HasPrefix(string(data), "-d Ubuntu -e sh -c ") {
		t.Errorf("wsl.exe %s", data)
	}
}

// needBrowser skips a test that finds the page's link by a browser of its own:
// a Mac's are in /Applications, not on $PATH.
func needBrowser(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		t.Skip("it would open the browser that's installed")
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
	var hello update
	if err := wsjson.Read(ctx, conn, &hello); err != nil || hello.Type != "hello" || hello.Version != protocol.Version {
		t.Fatalf("%+v %v", hello, err)
	}
	conn.Write(ctx, websocket.MessageText, []byte(`{"type":"run","id":1,"command":"echo hi"}`))
	for {
		var u update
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

// ^C in the app's terminal, or its closing, goes to all that run there, and so to
// ssh: the app still says goodbye to its sessions, which then don't stay.
func TestInterrupted(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGHUP} {
		dir := t.TempDir()
		// The host's processes aren't on the terminal; what ssh relays is lost with it.
		os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/bash\ncat | perl -MPOSIX -e 'setsid; exec @ARGV' sh -c \"$2\" | cat\n"), 0o755)
		// Not in dir: a socket's path may be 104 bytes on a Mac, whose
		// temporary folder's is long.
		run, err := os.MkdirTemp("", "run")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(run)
		env := append(os.Environ(), "CONSOLE_TEST_MAIN=1", "PATH="+dir+":"+os.Getenv("PATH"), "XDG_RUNTIME_DIR="+run)
		cmd := exec.Command(os.Args[0], "web", "-addr=127.0.0.1:0", "-ssh=host", "-ssh_console="+os.Args[0])
		cmd.Env = env
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		stderr, _ := cmd.StderrPipe()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for said := bufio.NewScanner(stderr); said.Scan() && !strings.Contains(said.Text(), "a session was ready"); {
		}
		go io.Copy(io.Discard, stderr)
		syscall.Kill(-cmd.Process.Pid, sig)
		cmd.Wait()
		list := exec.Command(os.Args[0], "sessions")
		list.Env = env
		out, err := list.Output()
		if err != nil || !regexp.MustCompile(` +closing `).Match(out) {
			t.Errorf("after %v: %v\n%s", sig, err, out)
		}
		for _, id := range regexp.MustCompile(`(?m)^[0-9a-f]{12}`).FindAllString(string(out), -1) {
			kill := exec.Command(os.Args[0], "sessions", "-kill", id)
			kill.Env = env
			kill.Run()
		}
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
	next := func(want string) update {
		t.Helper()
		for {
			var u update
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

// A session outlives its connection (its app's ssh, say, lost with all of
// its stdin, stdout and stderr at once), to be attached to again; and once
// its shell exits, removes its files.
func TestSessionOutlivesConnection(t *testing.T) {
	tmp := t.TempDir()
	start := func(args ...string) (*exec.Cmd, io.WriteCloser, *json.Decoder, io.Closer, io.Closer) {
		cmd := exec.Command(os.Args[0], append([]string{"server"}, args...)...)
		cmd.Env = append(os.Environ(), "CONSOLE_TEST_MAIN=1", "TMPDIR="+tmp)
		stdin, _ := cmd.StdinPipe()
		stdout, _ := cmd.StdoutPipe()
		stderr, _ := cmd.StderrPipe()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd, stdin, json.NewDecoder(stdout), stdout, stderr
	}
	next := func(updates *json.Decoder, want string) update {
		t.Helper()
		for {
			var u update
			if err := updates.Decode(&u); err != nil {
				t.Fatalf("waiting for %s: %v", want, err)
			}
			if u.Type == want {
				return u
			}
		}
	}

	cmd, stdin, updates, stdout, stderr := start("-shell", "bash")
	hello := next(updates, "hello")
	if hello.Session == "" || hello.Attached {
		t.Fatalf("%+v", hello)
	}
	io.WriteString(stdin, `{"type":"run","id":1,"command":"echo hi"}`+"\n")
	next(updates, "exit")
	if dirs, _ := filepath.Glob(filepath.Join(tmp, "console-*")); len(dirs) == 0 {
		t.Fatal("no session files")
	}
	stdout.Close()
	stderr.Close()
	stdin.Close()
	cmd.Wait()
	list := exec.Command(os.Args[0], "sessions")
	list.Env = append(os.Environ(), "CONSOLE_TEST_MAIN=1", "TMPDIR="+tmp)
	if out, err := list.Output(); err != nil || !regexp.MustCompile(hello.Session+` +detached `).Match(out) {
		t.Errorf("listed %v:\n%s", err, out)
	}

	cmd, stdin, updates, _, _ = start("-attach", hello.Session)
	if again := next(updates, "hello"); !again.Attached {
		t.Errorf("%+v", again)
	}
	if u := next(updates, "command"); u.Command != "echo hi" || *u.Code != 0 {
		t.Errorf("%+v", u)
	}
	if u := next(updates, "lines"); u.Content[0].Text() != "hi" {
		t.Errorf("%+v", u)
	}
	io.WriteString(stdin, `{"type":"run","id":2,"command":"exit 3"}`+"\n")
	if u := next(updates, "closed"); *u.Code != 3 {
		t.Errorf("closed %d", *u.Code)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("server: %v", err)
	}
	for i := 0; ; i++ {
		dirs, _ := filepath.Glob(filepath.Join(tmp, "console-*"))
		socks, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "raggedy-console", hello.Session+".*"))
		if len(dirs)+len(socks) == 0 {
			break
		}
		if i == 50 {
			t.Fatalf("left %v %v", dirs, socks)
		}
		time.Sleep(100 * time.Millisecond)
	}

	// A session that's gone says so.
	_, _, updates, _, _ = start("-attach", hello.Session)
	next(updates, "gone")
}
