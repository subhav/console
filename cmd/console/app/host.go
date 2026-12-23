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
	hostLinger = time.Minute
	// How long a connection has to answer, when a session is wanted, before
	// it's given up for another: a computer that slept may have a dead one.
	hostAnswer = 10 * time.Second
)

// A host is a child, console server -mux, that runs sessions where it is, each
// on a stream of the connection that its stdin and stdout are.
type host struct {
	mux *yamux.Session
}

// errLost is a host's that went before it answered.
var errLost = errors.New("the connection was lost")

// connect runs a host, and waits for it to say it's ready, sending the console
// first if it's not there; or if it ends before that, returns what went wrong.
// It gives the child to started.
func connect(console *remote, args []string, started func(*os.Process)) (*host, error) {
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
		if console.advice != "" && strings.Contains(stderr.String(), "not defined: -mux") {
			return nil, fmt.Errorf("The console there is older than this one: it can't run sessions for it (console server -mux). %s", console.advice)
		}
		if needsLibraries(stderr.String()) {
			return nil, fmt.Errorf("The console copied there needs libraries that it doesn't have, as some small systems don't. Build one that needs none (CGO_ENABLED=0 go build -o console-<os>-<arch> ./cmd/console), and put it beside this console, to be copied there%s", stderr.String())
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
	return &host{mux}, nil
}

// needsLibraries reports whether what sh says of a console it was to run is that
// it's not found, though it's there: it's the system's loader that isn't, for a
// program linked to its C library.
func needsLibraries(stderr string) bool {
	for line := range strings.Lines(stderr) {
		if strings.Contains(line, "/console: ") && (strings.Contains(line, "not found") || strings.Contains(line, "No such file")) {
			return true
		}
	}
	return false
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
func (h *host) open(ask map[string]string) (*session, error) {
	go h.check()
	stream, err := h.mux.OpenStream()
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
func (h *host) check() {
	answered := make(chan struct{})
	go func() {
		h.mux.Ping()
		close(answered)
	}()
	select {
	case <-answered:
	case <-time.After(hostAnswer):
		log.Printf("no answer in %v: connecting again", hostAnswer)
		h.mux.Close()
	}
}

// release closes the connection, if no session comes to need it.
func (h *host) release() {
	if h.mux.NumStreams() == 0 {
		time.AfterFunc(hostLinger, func() {
			if h.mux.NumStreams() == 0 {
				h.mux.Close()
			}
		})
	}
}
