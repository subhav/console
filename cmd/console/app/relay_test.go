package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

// The test binary is a host too, when asked: see fakeHost.
func TestMain(m *testing.M) {
	if os.Getenv("CONSOLE_TEST_HOST") != "" {
		runFakeHost()
		return
	}
	os.Exit(m.Run())
}

// fakeHost is a console server -mux whose sessions say hello, with what they were
// asked for, and then what they're told; and which adds a line to the file
// started, if it's given, as it starts.
func fakeHost(started string) Runner {
	return func(args ...string) *exec.Cmd {
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "CONSOLE_TEST_HOST=1", "CONSOLE_TEST_STARTED="+started)
		return cmd
	}
}

func runFakeHost() {
	if name := os.Getenv("CONSOLE_TEST_STARTED"); name != "" {
		f, _ := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		fmt.Fprintln(f, os.Getpid())
		f.Close()
	}
	fmt.Println("Welcome to the host")
	fmt.Printf(`{"type":"ready","version":%d}`+"\n", MuxVersion)
	a, b := net.Pipe()
	go func() { io.Copy(a, os.Stdin); os.Exit(0) }()
	go io.Copy(os.Stdout, a)
	mux, _ := yamux.Server(b, nil)
	for {
		s, err := mux.Accept()
		if err != nil {
			return
		}
		go func() {
			defer s.Close()
			in := bufio.NewReader(s)
			line, _ := in.ReadString('\n')
			var ask struct{ Type, Session string }
			json.Unmarshal([]byte(line), &ask)
			if ask.Type == "listening" || ask.Type == "connect" {
				// A port that says what it's told, till that ends.
				fmt.Fprintf(s, `{"type":%q}`+"\n", ask.Type)
				if ask.Type == "connect" {
					said, _ := io.ReadAll(in)
					fmt.Fprintf(s, "%s, it said", said)
				}
				return
			}
			if ask.Type == "sessions" {
				fmt.Fprintln(s, `{"type":"sessions","sessions":[{"id":"a"}]}`)
				return
			}
			version := Version
			if ask.Session == "old" {
				version = 99
			}
			if ask.Session == "starting" {
				fmt.Fprintln(s, `{"type":"note"}`) // its shell has yet to start
			}
			fmt.Fprintf(s, `{"type":"hello","version":%d,"session":%q,"asked":%s}`+"\n", version, ask.Session, strings.TrimSpace(line))
			said, _ := io.ReadAll(io.TeeReader(in, s))
			if name := os.Getenv("CONSOLE_TEST_STARTED"); name != "" {
				os.WriteFile(name+"-"+ask.Session, said, 0o600)
			}
		}()
	}
}

// hosts started, by their process ids.
func lines(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(data))
}

// Sessions share a connection, past what a host says first; one that's lost
// is made again; and each session's messages are its own.
func TestOpen(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	r := &Relay{Console: func() (*remote, error) { return &remote{run: fakeHost(started)}, nil }}
	open := func(id string) *session {
		t.Helper()
		s, err := r.open(map[string]any{"type": "attach", "session": id})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(s.first), `"session":"`+id+`"`) {
			t.Errorf("session %s: first %s", id, s.first)
		}
		return s
	}
	a, b := open("a"), open("b")
	io.WriteString(b.stream, `{"to":"b"}`+"\n")
	io.WriteString(a.stream, `{"to":"a"}`+"\n")
	for s, want := range map[*session]string{a: `{"to":"a"}`, b: `{"to":"b"}`} {
		if got, err := readMessage(s.out); string(got) != want {
			t.Errorf("got %s %v, want %s", got, err, want)
		}
	}
	a.end()
	if n := len(lines(t, started)); n != 1 {
		t.Errorf("%d connections, want 1", n)
	}

	if _, err := r.open(map[string]any{"type": "attach", "session": "old"}); err == nil || !strings.Contains(err.Error(), "version 99") {
		t.Errorf("a session of another version: %v", err)
	}

	// Lost.
	exec.Command("kill", lines(t, started)[0]).Run()
	if _, err := readMessage(b.out); err == nil {
		t.Error("a message, from a host that's gone")
	}
	b.end()
	c := open("c")
	if n := len(lines(t, started)); n != 2 {
		t.Errorf("%d connections, want 2", n)
	}
	go c.end()
	r.Close()
	if !r.conn.mux.IsClosed() {
		t.Error("the connection is open after Close")
	}
}

// A window of the app's own that's gone has its session told so, though it says
// nothing; but not one whose connection is lost, as when the computer sleeps.
func TestLost(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	r := &Relay{
		Console: func() (*remote, error) { return &remote{run: fakeHost(started)}, nil },
		Shown:   func(session string) bool { return session == "shown" || session == "starting" },
	}
	defer r.Close()
	srv := httptest.NewServer(r)
	defer srv.Close()
	for id, want := range map[string]string{"shown": "", "starting": "", "closed": `{"type":"bye"}` + "\n"} {
		conn, _, err := websocket.Dial(t.Context(), srv.URL+"?session="+id, &websocket.DialOptions{
			HTTPHeader: http.Header{"Origin": {nativeOrigins[0]}},
		})
		if err != nil {
			t.Fatal(err)
		}
		for msg := []byte{}; !bytes.Contains(msg, []byte("hello")); {
			if _, msg, err = conn.Read(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		conn.CloseNow()
		var said []byte
		for range 100 {
			if said, err = os.ReadFile(started + "-" + id); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err != nil || string(said) != want {
			t.Errorf("%s: the session was told %q (%v), want %q", id, said, err, want)
		}
	}
}

// A host that can't start says why.
func TestConnect(t *testing.T) {
	for script, want := range map[string]string{
		`echo '{"type":"ready","version":99}'; cat`:              "version 99",
		`echo it broke >&2; exit 1`:                              "didn't start:\n\nit broke",
		`echo "flag provided but not defined: -mux" >&2; exit 2`: "older than this one",
	} {
		r := &Relay{Console: func() (*remote, error) {
			return &remote{run: func(...string) *exec.Cmd { return exec.Command("sh", "-c", script) }, advice: "Update it."}, nil
		}}
		if _, err := r.open(map[string]any{"type": "start"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", script, err, want)
		}
	}
}

// Nor one where the console isn't found: there's none for it, or it's linked to
// libraries that aren't there.
func TestConnectNotFound(t *testing.T) {
	for advice, want := range map[string]string{
		"Build one for it.": "none here that runs there. Build one for it.",
		"":                  "CGO_ENABLED=0",
	} {
		console := &remote{
			run: func(...string) *exec.Cmd {
				return exec.Command("sh", "-c", `echo '{"type":"absent","system":"Linux armv7l","cache":"/c"}'; read -r said; exec /nosuch/console`)
			},
			send: func(a absent, to io.Writer) (string, error) {
				if a.arch() != "arm" {
					t.Errorf("absent: %+v", a)
				}
				_, err := io.WriteString(to, "0 -\n")
				return advice, err
			},
		}
		r := &Relay{Console: func() (*remote, error) { return console, nil }}
		if _, err := r.open(map[string]any{"type": "start"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("advice %q: %v, want %q", advice, err, want)
		}
	}
}

// The first page takes the session started ahead, once it has, rather than
// starting another. A console that's absent is sent what it needs, over the same
// connection; and what fails is tried again.
func TestSend(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	tries := 0
	r := &Relay{Console: func() (*remote, error) {
		return &remote{
			run: func(...string) *exec.Cmd {
				cmd := fakeHost(started)()
				cmd.Args = append([]string{"sh", "-c", `echo Welcome; echo '{"type":"absent","system":"Linux x86_64","cache":"/c"}'; read -r said; test "$said" = sent || { echo no room >&2; exit 1; }; exec "$0"`}, cmd.Path)
				cmd.Path = "/bin/sh"
				return cmd
			},
			send: func(a absent, to io.Writer) (string, error) {
				if a.os() != "linux" || a.arch() != "amd64" || a.Cache != "/c" {
					t.Errorf("absent: %+v", a)
				}
				if tries++; tries == 1 {
					return "", errors.New("the console can't be read")
				}
				_, err := io.WriteString(to, "sent\n")
				return "", err
			},
		}, nil
	}}
	r.Start()
	if _, err := r.take(); err == nil || !strings.Contains(err.Error(), "no room") {
		t.Fatalf("took %v, want the error", err)
	}
	for range 2 {
		s, err := r.take()
		if err != nil {
			t.Fatal(err)
		}
		s.end()
	}
	r.Close()
	if n := len(lines(t, started)); tries != 2 || n != 1 {
		t.Errorf("sent %d times, want 2, for %d hosts, want 1", tries, n)
	}
}
