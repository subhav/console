// The connection to a host: one, for all the sessions there.

package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/yamux"
)

// MuxVersion is the version of what the app and console server -mux say to
// each other (server.MuxVersion), besides the sessions' messages.
const MuxVersion = 1

const (
	// How long a connection is kept with no session on it: a page that
	// reloads, or a window opened after the last closed, needn't wait.
	linger = time.Minute
	// How long a connection has to answer, when a session is wanted, before
	// it's given up for another: a computer that slept may have a dead one.
	answerWithin = 10 * time.Second
)

// A connection to a host is a child, console server -mux, that runs sessions
// there: its stdin and stdout, which carry a stream for each.
type connection struct {
	mux *yamux.Session
}

// errLost is a connection's that went before it answered.
var errLost = errors.New("the connection was lost")

// connect connects to a host, and waits for it to say it's ready, sending the console
// first if it's not there; or if it ends before that, returns what went wrong.
// It gives the child to started.
func connect(console *remote, args []string, started func(*os.Process)) (*connection, error) {
	cmd := console.run(append([]string{"server", "-mux"}, args...)...)
	quiet(cmd)
	uninterrupted(cmd)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	// What it says goes to the log, and the last of it explains a failure.
	var stderr tail
	cmd.Stderr = io.MultiWriter(log.Writer(), &stderr)
	cmd.WaitDelay = time.Second // for a child of its own that has its stderr
	began := time.Now()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	started(cmd.Process)
	p := &pipes{Reader: bufio.NewReader(out), Writer: in, cmd: cmd, out: out}
	ready, err := readMessage(p.Reader)
	for err == nil && isAbsent(ready) {
		// If it can't be sent, the host says why.
		if err := console.supply(ready, in); err != nil {
			log.Print(err)
			in.Close()
		}
		ready, err = readMessage(p.Reader)
	}
	if err != nil {
		in.Close()
		cmd.Wait()
		// 127 is sh's, for one that's not found (126 is a Mac's); or that is,
		// but not the system's loader for the C library it's linked to. If only
		// the library is too old, the loader says so.
		notFound := console.send != nil && (slices.Contains([]int{126, 127}, cmd.ProcessState.ExitCode()) || strings.Contains(stderr.String(), "version `GLIBC_"))
		switch {
		case console.advice != "" && strings.Contains(stderr.String(), "not defined: -mux"):
			return nil, fmt.Errorf("The console there is older than this one: it can't run sessions for it (console server -mux). %s", console.advice)
		case console.advice != "" && notFound:
			return nil, fmt.Errorf("There's no console there, and none here that runs there. %s", console.advice)
		case notFound:
			return nil, errors.New("The console copied there needs libraries that aren't there, as on some small or old systems. Build one that needs none (CGO_ENABLED=0 go build ./cmd/console).")
		}
		return nil, fmt.Errorf("the console didn't start%s", stderr.String())
	}
	var is struct{ Version int }
	json.Unmarshal(ready, &is)
	if is.Version != MuxVersion {
		p.Close()
		cmd.Wait()
		return nil, fmt.Errorf("The console there speaks version %d of server -mux's protocol, and this one %d: update the older", is.Version, MuxVersion)
	}
	config := yamux.DefaultConfig()
	config.LogOutput = log.Writer()
	// It asks if the other end is there every 30 s, and waits this long for an
	// answer. A write waits as long for those before it, which over a slow
	// network may be a while, before it fails its stream.
	config.ConnectionWriteTimeout = 30 * time.Second
	mux, err := yamux.Client(p, config)
	if err != nil {
		return nil, err
	}
	log.Printf("connected in %v", time.Since(began).Round(time.Millisecond))
	go func() {
		<-mux.CloseChan()
		cmd.Wait()
	}()
	return &connection{mux}, nil
}

// pipes are a child's stdin and stdout, as a connection.
type pipes struct {
	*bufio.Reader // stdout
	io.Writer     // stdin
	cmd           *exec.Cmd
	out           io.Closer
}

// Close ends the child, which ends a read from it; and where a child of its
// own has its stdout, closing that does, but on Windows would wait for it.
func (p *pipes) Close() error {
	go p.out.Close()
	return p.cmd.Process.Kill()
}

func (p *pipes) Read(b []byte) (int, error)  { return p.Reader.Read(b) }
func (p *pipes) Write(b []byte) (int, error) { return p.Writer.Write(b) }

// open asks for a session, and reads its first message.
func (c *connection) open(ask map[string]any) (*session, error) {
	go c.check()
	stream, err := c.mux.OpenStream()
	if err != nil {
		return nil, errLost
	}
	s := &session{stream: stream, out: bufio.NewReader(stream), ended: make(chan struct{})}
	line, _ := json.Marshal(ask)
	stream.Write(append(line, '\n'))
	if s.first, err = readMessage(s.out); err != nil {
		stream.Close()
		return nil, errLost
	}
	return s, nil
}

// check closes the connection if it doesn't answer.
func (c *connection) check() {
	answered := make(chan struct{})
	go func() {
		c.mux.Ping()
		close(answered)
	}()
	select {
	case <-answered:
	case <-time.After(answerWithin):
		log.Printf("no answer in %v: connecting again", answerWithin)
		c.mux.Close()
	}
}

// release closes the connection, if nothing comes to need it.
func (c *connection) release() {
	if c.mux.NumStreams() == 0 {
		time.AfterFunc(linger, func() {
			if c.mux.NumStreams() == 0 {
				c.mux.Close()
			}
		})
	}
}
