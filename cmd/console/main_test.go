//go:build !windows

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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
		console(nil, "sessions", "-kill", strings.TrimSuffix(filepath.Base(sock), ".sock")).Run()
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

// console is a console to run, with env besides the test's own.
func console(env []string, args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(append(os.Environ(), "CONSOLE_TEST_MAIN=1"), env...)
	return cmd
}

// serving is a console server's process.
type serving struct {
	*exec.Cmd
	t       *testing.T
	stdin   io.WriteCloser
	updates *json.Decoder
	lose    func() // closes its stdin, stdout and stderr, at once
}

func startServer(t *testing.T, env []string, args ...string) *serving {
	t.Helper()
	cmd := console(env, append([]string{"server"}, args...)...)
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return &serving{cmd, t, stdin, json.NewDecoder(stdout), func() {
		stdout.Close()
		stderr.Close()
		stdin.Close()
	}}
}

// next is the next update of a type, past any others.
func (s *serving) next(want string) update {
	s.t.Helper()
	for {
		var u update
		if err := s.updates.Decode(&u); err != nil {
			s.t.Fatalf("waiting for %s: %v", want, err)
		}
		if u.Type == want {
			return u
		}
	}
}

func (s *serving) run(id int, command string) {
	fmt.Fprintf(s.stdin, `{"type":"run","id":%d,"command":%q}`+"\n", id, command)
}

// exit has the session's shell exit, and with it the session and the server.
func (s *serving) exit(id int) {
	s.t.Helper()
	s.run(id, "exit 3")
	if u := s.next("closed"); *u.Code != 3 {
		s.t.Errorf("closed %d", *u.Code)
	}
	if err := s.Wait(); err != nil {
		s.t.Errorf("server: %v", err)
	}
}

// A session ends with its shell, saying so.
func TestSession(t *testing.T) {
	s := startServer(t, nil, "-shell", "bash")
	s.next("hello")
	io.WriteString(s.stdin, "not JSON\n")
	s.next("error")
	s.run(1, "echo hi")
	if u := s.next("lines"); len(u.Content) != 1 || u.Content[0].Text() != "hi" {
		t.Errorf("lines %+v", u.Content)
	}
	s.next("exit")
	s.exit(2)
}

// A session outlives its connection (its app's ssh, say, lost with all of
// its stdin, stdout and stderr at once), to be attached to again; and once
// its shell exits, removes its files.
func TestSessionOutlivesConnection(t *testing.T) {
	tmp := t.TempDir()
	env := []string{"TMPDIR=" + tmp}
	s := startServer(t, env, "-shell", "bash")
	hello := s.next("hello")
	if hello.Session == "" || hello.Attached {
		t.Fatalf("%+v", hello)
	}
	s.run(1, "echo hi")
	s.next("exit")
	if dirs, _ := filepath.Glob(filepath.Join(tmp, "console-*")); len(dirs) == 0 {
		t.Fatal("no session files")
	}
	s.lose()
	s.Wait()
	if out, err := console(env, "sessions").Output(); err != nil || !regexp.MustCompile(hello.Session+` +detached `).Match(out) {
		t.Errorf("listed %v:\n%s", err, out)
	}

	s = startServer(t, env, "-attach", hello.Session)
	if again := s.next("hello"); !again.Attached {
		t.Errorf("%+v", again)
	}
	if u := s.next("command"); u.Command != "echo hi" || *u.Code != 0 {
		t.Errorf("%+v", u)
	}
	if u := s.next("lines"); u.Content[0].Text() != "hi" {
		t.Errorf("%+v", u)
	}
	s.exit(2)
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
	startServer(t, env, "-attach", hello.Session).next("gone")
}
