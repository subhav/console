package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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
			var ask struct{ Type, Session, Dir string }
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
			fmt.Fprintf(s, `{"type":"hello","version":%d,"session":%q,"asked":%s}`+"\n", version, ask.Session, strings.TrimSpace(line))
			said, _ := io.ReadAll(io.TeeReader(in, s))
			if name := os.Getenv("CONSOLE_TEST_STARTED"); name != "" {
				name += "-" + ask.Session + ask.Dir
				os.WriteFile(name+".part", said, 0o600)
				os.Rename(name+".part", name) // there only once it's all there
			}
		}()
	}
}

// relayTo is a relay to a console, once it's there.
func relayTo(console *remote) *Relay {
	return &Relay{Console: func() (*remote, error) { return console, nil }}
}

// lines are the hosts started, by their process ids.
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
	r := relayTo(&remote{run: fakeHost(started)})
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

// A page in this process, as those of the app's own windows are.
type fakePage struct {
	said chan []byte // by the page; closed as it goes
	told chan []byte
}

func (p *fakePage) Receive() ([]byte, error) {
	if msg, ok := <-p.said; ok {
		return msg, nil
	}
	return nil, io.EOF
}

func (p *fakePage) Send(msg []byte) error { p.told <- msg; return nil }
func (*fakePage) Close() error            { return nil }

// A page that's gone has its session told so, but not one whose connection is
// lost, as when the computer sleeps: whichever way it's connected.
func TestLost(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	r := relayTo(&remote{run: fakeHost(started)})
	defer r.Close()
	s := &server{sessions: &hosts{relays: map[string]*Relay{"": r}}, token: "t"}
	port := httptest.NewServer(s.portHandler())
	defer port.Close()

	socket := func(leave func(*websocket.Conn)) func(string) {
		return func(ask string) {
			conn, _, err := websocket.Dial(t.Context(), port.URL+"/ws?token=t", nil)
			if err != nil {
				t.Fatal(err)
			}
			conn.Write(t.Context(), websocket.MessageText, []byte(ask))
			if _, msg, err := conn.Read(t.Context()); !bytes.Contains(msg, []byte("hello")) {
				t.Fatalf("%s %v", msg, err)
			}
			leave(conn)
		}
	}
	inProcess := func(says ...string) func(string) {
		return func(ask string) {
			p := &fakePage{said: make(chan []byte, 9), told: make(chan []byte, 9)}
			p.said <- []byte(ask)
			go s.serve(p)
			if msg := <-p.told; !bytes.Contains(msg, []byte("hello")) {
				t.Fatalf("%s", msg)
			}
			for _, msg := range says {
				p.said <- []byte(msg)
			}
			close(p.said)
		}
	}
	const bye, detach = `{"type":"bye"}` + "\n", `{"type":"detach"}` + "\n"
	for id, tt := range map[string]struct {
		visit  func(ask string)
		want   string
		starts bool // it's a new one
	}{
		"lost":       {socket(func(c *websocket.Conn) { c.CloseNow() }), "", false},
		"went":       {socket(func(c *websocket.Conn) { c.Close(websocket.StatusGoingAway, "") }), bye, false},
		"in-process": {inProcess(), bye, false},
		// Where the user has windows leave their sessions running: but not one
		// whose tab they've closed, or that nothing's been run in.
		"kept":   {inProcess(), detach, false},
		"closed": {inProcess(`{"type": "bye"}`), bye + bye, false},
		"left":   {inProcess(`{"type":"run"}`, `{"type":"leave"}`), `{"type":"run"}` + "\n" + bye, false},
		"unused": {inProcess(), bye, true},
		"ran":    {inProcess(`{"type":"run"}`), `{"type":"run"}` + "\n" + detach, true},
		"used":   {inProcess(`{"type":"used"}`), detach, true}, // which it isn't told
	} {
		set := appSettings{KeepSessions: "always"}
		if tt.want == bye && !tt.starts {
			set.KeepSessions = ""
		}
		r.Settings = func() appSettings { return set }
		by := "session"
		if tt.starts {
			by = "dir"
		}
		tt.visit(`{"` + by + `":"` + id + `"}`)
		var said []byte
		var err error
		for range 100 {
			if said, err = os.ReadFile(started + "-" + id); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err != nil || string(said) != tt.want {
			t.Errorf("%s: the session was told %q (%v), want %q", id, said, err, tt.want)
		}
	}
}

// On a port, all but the client's files take the token.
func TestPortHandler(t *testing.T) {
	s := &server{sessions: &hosts{}, token: "t", client: fstest.MapFS{"index.html": {}, "src/a.js": {}}}
	h := s.portHandler()
	for path, want := range map[string]int{
		"/": 200, "/src/a.js": 200, "/build?token=t": 200,
		"/build": 401, "/build?token=u": 401, "/ws": 401, "/sessions": 401, "/other": 401,
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost"+path, nil))
		if w.Code != want {
			t.Errorf("%s: %d, want %d", path, w.Code, want)
		}
	}
}

// Nor is a page of another site let in, though it has the token.
func TestOrigin(t *testing.T) {
	port := httptest.NewServer((&server{sessions: &hosts{}, token: "t"}).portHandler())
	defer port.Close()
	for origin, want := range map[string]bool{port.URL: true, "http://elsewhere.localhost": false} {
		conn, _, err := websocket.Dial(t.Context(), port.URL+"/ws?token=t", &websocket.DialOptions{HTTPHeader: map[string][]string{"Origin": {origin}}})
		if (err == nil) != want {
			t.Errorf("from %s: %v", origin, err)
		}
		if err == nil {
			conn.CloseNow()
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
		r := relayTo(&remote{run: func(...string) *exec.Cmd { return exec.Command("sh", "-c", script) }, advice: "Update it."})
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
		r := relayTo(&remote{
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
		})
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
	r := relayTo(&remote{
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
	})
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

// A new session is as its place says, or else the flags, or else the settings.
func TestStart(t *testing.T) {
	set := appSettings{sessionDefaults: sessionDefaults{Folder: "~/src", Shell: oneOrMore{"fish"}, KeepOutput: 8}}
	for _, c := range []struct {
		args               []string
		at                 place
		dir, shell, prefer string
	}{
		{nil, place{}, "~/src", "", "fish"},
		{nil, place{Dir: "/tmp"}, "/tmp", "", "fish"},
		{nil, place{Shell: "zsh"}, "~/src", "zsh", "fish"},
		{[]string{"-dir=/srv"}, place{}, "", "", "fish"},
		{[]string{"-dir=/srv", "-shell=bash"}, place{Dir: "/tmp"}, "/tmp", "", ""},
	} {
		r := &Relay{Args: c.args, Settings: func() appSettings { return set }}
		got := r.startMessage(c.at)
		if got["dir"] != c.dir || got["shell"] != c.shell || strings.Join(got["preferredShells"].(oneOrMore), " ") != c.prefer || got["keepOutput"] != 8 {
			t.Errorf("with %q, at %+v: %v", c.args, c.at, got)
		}
	}
}
