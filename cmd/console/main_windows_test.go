package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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

	"github.com/raggedy/console/internal/lines"
)

// The console as it's installed, in $CONPTY_DIR: console.exe, and console.com,
// which runs sessions (cmd/conptyprobe/test.sh builds them).
func installed(t *testing.T, name string, args ...string) *exec.Cmd {
	t.Helper()
	dir := os.Getenv("CONPTY_DIR")
	if dir == "" {
		t.Skip("no $CONPTY_DIR")
	}
	return exec.Command(filepath.Join(dir, name), args...)
}

// update is any update, as the tests read them.
type update struct {
	Type    string
	Session string
	Dir     string
	Home    string
	Command string
	Code    *int
	Content []lines.Line
}

func next(t *testing.T, want string, read func(*update) error) update {
	t.Helper()
	for {
		var u update
		if err := read(&u); err != nil {
			t.Fatalf("waiting for %s: %v", want, err)
		}
		if u.Type == want {
			return u
		}
	}
}

// Git's bash serves too, and is offered.
func TestGitBash(t *testing.T) {
	cmd := installed(t, "console.com", "server", "-shell=bash", "-dir="+t.TempDir())
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
	defer stop.Stop()
	from := json.NewDecoder(out)
	read := func(u *update) error { return from.Decode(u) }
	began := time.Now()
	hello := next(t, "hello", read)
	t.Logf("ready in %v: %+v", time.Since(began), hello)
	fmt.Fprintln(in, `{"type":"run","id":1,"command":"echo $BASH"}`)
	if u := next(t, "lines", read); u.Content[0].Text() != "/usr/bin/bash" {
		t.Errorf("%+v", u)
	}
	fmt.Fprintln(in, `{"type":"run","id":2,"command":"exit 3"}`)
	if u := next(t, "closed", read); *u.Code != 3 {
		t.Errorf("closed %+v", u)
	}
	in.Close()
	cmd.Wait()
}

// A session outlives its connection, is listed, can be attached to again, and
// ends, and leaves no files.
func TestSession(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMP", temp)
	began := time.Now()
	connect := func(args ...string) (io.WriteCloser, func(string) update) {
		cmd := installed(t, "console.com", append([]string{"server"}, args...)...)
		in, _ := cmd.StdinPipe()
		out, _ := cmd.StdoutPipe()
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stop := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
		t.Cleanup(func() { stop.Stop(); in.Close(); cmd.Wait() })
		from := json.NewDecoder(out)
		return in, func(want string) update {
			t.Helper()
			return next(t, want, func(u *update) error { return from.Decode(u) })
		}
	}
	in, next := connect("-dir=" + t.TempDir())
	hello := next("hello")
	t.Logf("ready in %v: %+v", time.Since(began), hello)
	fmt.Fprintln(in, `{"type":"run","id":1,"command":"'hi'"}`)
	if u := next("lines"); u.Content[0].Text() != "hi" {
		t.Errorf("%+v", u)
	}
	next("exit")
	in.Close()

	list := func() string {
		out, err := installed(t, "console.com", "sessions", "-wsl=false").CombinedOutput()
		if err != nil {
			t.Errorf("%v: %s", err, out)
		}
		return string(out)
	}
	for i := 0; !strings.Contains(list(), "detached"); i++ {
		if i == 20 {
			t.Fatalf("listed:\n%s", list())
		}
		time.Sleep(100 * time.Millisecond)
	}
	in, next = connect("-attach", hello.Session)
	if u := next("command"); u.Command != "'hi'" {
		t.Errorf("%+v", u)
	}
	fmt.Fprintln(in, `{"type":"run","id":2,"command":"exit 3"}`)
	if u := next("closed"); *u.Code != 3 {
		t.Errorf("closed %+v", u)
	}
	time.Sleep(time.Second)
	if got := list(); strings.Contains(got, hello.Session) {
		t.Errorf("still listed:\n%s", got)
	}
	if left, _ := filepath.Glob(filepath.Join(temp, "console-*", "*")); len(left) > 0 {
		t.Errorf("left %q", left)
	}
}

// The app, a windowed program whose sessions are in WSL, runs others on Windows
// itself, by console.com.
func TestApp(t *testing.T) {
	cmd := installed(t, "console.exe", "web", "-wsl=Nowhere", "-addr=127.0.0.1:0")
	// Where its log is, as it has no terminal, and its sessions'. One that's ending
	// has its own open.
	cache, err := os.MkdirTemp("", "app")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(cache)
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+cache)
	cmd.Stderr = struct{ io.Writer }{io.Discard} // a pipe
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	said := func() string {
		log, _ := os.ReadFile(filepath.Join(cache, "raggedy-console", "app.log"))
		return string(log)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
		t.Log(said())
	}()
	var link *url.URL
	for i := 0; link == nil; i++ {
		if i == 100 {
			t.Fatal("no link")
		}
		time.Sleep(100 * time.Millisecond)
		if _, at, ok := strings.Cut(said(), "Open "); ok && strings.Contains(at, "\n") {
			at, _, _ = strings.Cut(at, "\n")
			link, _ = url.Parse(at)
		}
	}
	about, _ := url.ParseQuery(link.Fragment)
	token := about.Get("token")
	if res, err := http.Get("http://" + link.Host + "/hosts?token=" + token); err != nil {
		t.Error(err)
	} else {
		known, _ := io.ReadAll(res.Body)
		t.Logf("hosts: %s", known)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+link.Host+"/ws?token="+token, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"http://" + link.Host}}})
	if err != nil {
		t.Fatal(err)
	}
	conn.Write(ctx, websocket.MessageText, []byte(`{"host":"windows:"}`))
	read := func(u *update) error { return wsjson.Read(ctx, conn, u) }
	t.Logf("%+v", next(t, "host", read))
	t.Logf("%+v", next(t, "hello", read))
	conn.Write(ctx, websocket.MessageText, []byte(`{"type":"run","id":1,"command":"cmd /c ver"}`))
	if u := next(t, "exit", read); *u.Code != 0 {
		t.Errorf("%+v", u)
	}
	conn.Write(ctx, websocket.MessageText, []byte(`{"type":"bye"}`))
	conn.Close(websocket.StatusNormalClosure, "")
}
