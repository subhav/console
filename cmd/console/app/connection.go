// The connection to a host: one, for all the sessions there.

package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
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

// errLost is for a connection that's gone, or went before it answered.
var errLost = errors.New("the connection was lost")

// connect connects to a host, sending the console there first if it's absent, and
// waits for it to say it's ready. It gives the child to started, as soon as it runs.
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
		console.supply(ready, in)
		ready, err = readMessage(p.Reader)
	}
	if err != nil {
		in.Close()
		cmd.Wait()
		return nil, console.failure(cmd.ProcessState.ExitCode(), stderr.String())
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

// Close ends the child, and with it any read from it. If a child of its own still
// has its stdout, only closing that ends the read; but on Windows, that waits for
// the read, so nothing waits for it.
func (p *pipes) Close() error {
	go p.out.Close()
	return p.cmd.Process.Kill()
}

// open asks for a session, and reads its first message.
func (c *connection) open(ask map[string]any) (*session, error) {
	return c.openWhile(context.Background(), ask)
}

// openWhile is open, for an answer that may take a while: once ctx is done, the
// host is told that nobody waits for it.
func (c *connection) openWhile(ctx context.Context, ask map[string]any) (*session, error) {
	go c.check()
	stream, err := c.mux.OpenStream()
	if err != nil {
		return nil, errLost
	}
	s := &session{stream: stream, out: bufio.NewReader(stream), ended: make(chan struct{})}
	line, _ := json.Marshal(ask)
	stream.Write(append(line, '\n'))
	defer context.AfterFunc(ctx, func() { stream.Close() })()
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
