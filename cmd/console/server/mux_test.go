package server

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/yamux"
)

// A file is read, or opened, on a stream of its own.
func TestFiles(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir()) // a Mac's is under a link
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hi\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "tool"), nil, 0o755)
	here, there := net.Pipe()
	app, _ := yamux.Client(here, nil)
	mux, _ := yamux.Server(there, nil)
	defer app.Close()
	go func() {
		for {
			s, err := mux.AcceptStream()
			if err != nil {
				return
			}
			go func() {
				defer s.Close()
				serveStream(s, Config{})
			}()
		}
	}()
	for _, test := range [][2]string{
		{`{"type":"read","uri":"file://` + dir + `/a.txt"}`, `{"kind":"text/plain; charset=utf-8","type":"read"}` + "\nhi\n"},
		{`{"type":"read","uri":"file://` + dir + `"}`, `{"type":"error","message":"can't show ` + filepath.Base(dir) + `: it isn't a file"}` + "\n"},
		{`{"type":"open","uri":"file://` + dir + `/tool"}`, `{"program":"` + dir + `/tool","type":"open"}` + "\n"},
	} {
		s, err := app.OpenStream()
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(s, test[0]+"\n")
		s.Close()
		if got, _ := io.ReadAll(s); string(got) != test[1] {
			t.Errorf("%s: %q, want %q", test[0], got, test[1])
		}
	}
}

func TestListening(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0", ":0"} {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Logf("%s: %v", addr, err) // no IPv6
			continue
		}
		port := ln.Addr().(*net.TCPAddr).Port
		if !listening(port) {
			t.Errorf("%s isn't", addr)
		}
		if conn, err := dialHere(port); err != nil {
			t.Errorf("%s: %v", addr, err)
		} else {
			conn.Close()
		}
		ln.Close()
		if listening(port) {
			t.Errorf("%s is, though it's closed", addr)
		}
	}
}
