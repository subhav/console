package server

import (
	"bufio"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What a client asks of the host is answered, and the rest goes on to what its
// connection is for; whose own lines aren't broken into.
func TestClient(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	c := &client{out: w}
	answered := make(chan struct{})
	var passed strings.Builder
	go func() {
		say := c.lines()
		io.WriteString(say, `{"half":`)
		c.pass(strings.NewReader(`{"type":"run","id":1}`+"\n"+
			`{"type":"read","req":7,"uri":"`+(&url.URL{Scheme: "file", Path: path}).String()+`"}`+"\n"+
			`{"jsonrpc":"2.0"}`), &passed)
		// The answer has been read once this has.
		<-answered
		io.WriteString(say, "1}\n{")
		io.WriteString(say, "}\n")
		w.Close()
	}()
	in := bufio.NewScanner(r)
	for i, want := range []string{`{"type":"file","req":7,"data":"hi"}`, `{"half":1}`, `{}`} {
		if !in.Scan() || in.Text() != want {
			t.Fatalf("%s, want %s", in.Text(), want)
		}
		if i == 0 {
			close(answered)
		}
	}
	if want := `{"type":"run","id":1}` + "\n" + `{"jsonrpc":"2.0"}`; passed.String() != want {
		t.Errorf("passed on %s, want %s", &passed, want)
	}
}
