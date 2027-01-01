package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/cmd/console/session/protocol"
)

// defaultAgent is the coding agent run if no other is asked for: Claude's,
// from npm's @agentclientprotocol/claude-agent-acp.
const defaultAgent = "claude-agent-acp"

// installAgent is what puts it there.
const installAgent = "npm install -g @agentclientprotocol/claude-agent-acp"

// agentGrace is how long an agent has to end by itself, once it's told no more.
const agentGrace = 500 * time.Millisecond

// runWait is how long a command of ours may take.
const runWait = 5 * time.Second

// An agentSession is a session with a coding agent in place of a shell: a
// program that speaks the Agent Client Protocol, JSON-RPC, a message a line, on
// its stdin and stdout. What's said is between it and the clients
// (web/src/agent.js). The session keeps all of it, both ways, and tells it to
// each client that joins, which is then where the others are: so an agent goes
// on with none, and can be gone back to. For the list of sessions, it heeds a
// little of it (agentTalk).
type agentSession struct {
	id, dir string
	command string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	done    chan struct{}
	exited  chan struct{} // the agent has; the session may go on, to say why
	told    chan struct{} // closed once a client has joined, or none is to
	release func()        // closes told
	closing sync.Once
	telling sync.Mutex // held to tell the agent something, which may take it a while to read

	mu       sync.Mutex
	onChange func()
	clients  map[*lineConn]bool
	log      [][]byte // what's been said, as clients are told it: agentSaid
	talk     agentTalk
	status   []protocol.Shown // of the repo it's in, as clients have been told

	looking sync.Mutex // held to see what that is
}

// An agentHello is what a client is told first: the folder the agent's in, and
// the time there, as what follows is told with.
type agentHello struct {
	Type    string `json:"type"` // "agent"
	Session string `json:"session"`
	Dir     string `json:"dir"`
	Now     int64  `json:"now"` // in ms since the epoch
}

// agentSaid is a message of the agent's, or of a client's to it, as all clients
// are told of it. The nth of the session's is always the same, so one that
// comes back knows which it has had. After what's been said, one that joins is
// told "live".
type agentSaid struct {
	Type    string          `json:"type"`        // "said"
	N       int             `json:"n,omitempty"` // from 1; none for what's not kept
	From    string          `json:"from"`        // "client" or "agent"
	At      int64           `json:"at"`          // in ms since the epoch
	Message json.RawMessage `json:"message"`
}

// startAgent starts an agent in dir. command is a line of shell, for the user's
// login shell, which has the $PATH that their startup files set: over ssh, this
// process hasn't.
func startAgent(id, command, dir string) (*agentSession, error) {
	a := &agentSession{id: id, dir: dir, command: cmp.Or(command, defaultAgent), clients: map[*lineConn]bool{},
		done: make(chan struct{}), exited: make(chan struct{}), told: make(chan struct{})}
	a.release = sync.OnceFunc(func() { close(a.told) })
	if a.dir == "" {
		a.dir, _ = os.UserHomeDir()
	}
	a.cmd = exec.Command(cmp.Or(os.Getenv("SHELL"), "sh"), "-l", "-c", a.command)
	a.cmd.Dir = a.dir
	a.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // to end with all it runs
	a.cmd.WaitDelay = time.Second
	var said lastSaid
	a.cmd.Stdout, a.cmd.Stderr = &lineWriter{heard: a.heard}, io.MultiWriter(log.Writer(), &said)
	var err error
	if a.stdin, err = a.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if err := a.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		err := a.cmd.Wait()
		close(a.exited)
		a.ended(err, string(said))
	}()
	return a, nil
}

// ended says why the agent has, if it failed, and ends the session: but if no
// client has come yet, once one has heard that.
func (a *agentSession) ended(err error, said string) {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		program := strings.Fields(a.command)[0]
		message := strings.TrimSpace(fmt.Sprintf("%s ended: %v\n%s", program, err, said))
		if exit.ExitCode() == 127 { // a shell's, for what it can't find; or env's, for what runs a script
			message = fmt.Sprintf("Couldn’t find %s on this host, or what runs it:\n%s", program, said)
			if a.command == defaultAgent {
				message += "\nIt connects Claude to the console, needs Node.js on your login shell’s $PATH, and comes from npm:\n" + installAgent
			}
		}
		data, _ := protocol.Encode(protocol.Error{Message: message})
		a.mu.Lock()
		a.tell(append(data, '\n'))
		a.mu.Unlock()
		select {
		case <-a.told:
		case <-time.After(firstWait):
		}
	}
	a.mu.Lock() // not as one joins
	defer a.mu.Unlock()
	close(a.done)
}

// tell keeps a message for clients to come, and tells it to those there are.
// a.mu is held.
func (a *agentSession) tell(line []byte) {
	a.log = append(a.log, line)
	for c := range a.clients {
		c.send(line)
	}
}

// said is a message as clients are told it. a.mu is held.
func (a *agentSession) said(from string, message []byte) {
	s := agentSaid{Type: "said", From: from, At: time.Now().UnixMilli(), Message: message}
	kept := !isAside(message)
	if kept {
		s.N = len(a.log) + 1
	}
	data, err := json.Marshal(s)
	if err != nil {
		log.Printf("not a message, from the %s: %s", from, message)
		return
	}
	data = append(data, '\n')
	if !kept {
		for c := range a.clients {
			c.send(data)
		}
		return
	}
	a.tell(data)
	was := a.talk.state
	if a.talk.heed(from, message) && a.onChange != nil {
		a.onChange()
	}
	if now := a.talk.state; now != was && now.State != "working" {
		go a.look() // as it may have changed branches
	}
}

// look tells the clients of the repo the agent's in, if that has changed.
func (a *agentSession) look() {
	a.looking.Lock()
	defer a.looking.Unlock()
	status := session.RepoStatus(a.dir, a.run)
	a.mu.Lock()
	defer a.mu.Unlock()
	if slices.Equal(status, a.status) {
		return
	}
	a.status = status
	for c := range a.clients {
		a.tellStatus(c)
	}
}

// tellStatus is as a shell's session does. a.mu is held.
func (a *agentSession) tellStatus(c *lineConn) {
	data, _ := protocol.Encode(protocol.Status{Status: a.status})
	c.send(append(data, '\n'))
}

// run runs a command in the agent's folder, as the agent itself was, for its
// $PATH, and returns the last line it wrote: the user's startup files may write
// some first.
func (a *agentSession) run(command string) string {
	ctx, cancel := context.WithTimeout(context.Background(), runWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, cmp.Or(os.Getenv("SHELL"), "sh"), "-l", "-c", command)
	cmd.Dir, cmd.WaitDelay = a.dir, time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return lines[len(lines)-1]
}

// heard is a line that the agent wrote.
func (a *agentSession) heard(line []byte) {
	if line = bytes.TrimSpace(line); len(line) == 0 {
		return
	}
	if line[0] != '{' { // the user's startup files may write too
		log.Printf("not a message: %s", line)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.said("agent", line)
}

// Heard passes a client's message to the agent, once all have been told of it.
func (a *agentSession) Heard(_ *lineConn, line []byte) {
	line = bytes.TrimSpace(line)
	if !json.Valid(line) {
		return
	}
	a.telling.Lock()
	defer a.telling.Unlock()
	if !isAside(line) {
		a.mu.Lock()
		a.said("client", line)
		a.mu.Unlock()
	}
	// Not with a.mu held: it may not read this till what it writes is heard.
	a.stdin.Write(append(line, '\n'))
}

func (a *agentSession) Join(c *lineConn) {
	hello, _ := json.Marshal(agentHello{Type: "agent", Session: a.id, Dir: a.dir, Now: time.Now().UnixMilli()})
	a.mu.Lock()
	defer a.mu.Unlock()
	c.send(append(hello, '\n'))
	for _, line := range a.log {
		c.send(line)
	}
	c.send([]byte(message("live")))
	if len(a.status) > 0 {
		a.tellStatus(c)
	}
	go a.look()
	a.clients[c] = true
	a.release()
}

func (a *agentSession) Leave(c *lineConn) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.clients, c)
}

func (a *agentSession) Info() Info {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Info{
		Info:  session.Info{ID: a.id, Shell: "agent", Dir: a.dir, Command: a.talk.title, Activity: a.talk.activity()},
		Agent: cmp.Or(a.talk.conversation, "new"),
	}
}

func (a *agentSession) Log(int) sessionLog { return sessionLog{} }

func (a *agentSession) Done() <-chan struct{} { return a.done }

func (a *agentSession) OnChange(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.onChange = f
}

// Close ends the agent: by telling it no more, or if that won't do, with all it
// runs.
func (a *agentSession) Close() {
	a.closing.Do(func() {
		a.stdin.Close()
		select {
		case <-a.exited:
		case <-time.After(agentGrace):
			syscall.Kill(-a.cmd.Process.Pid, syscall.SIGKILL)
		}
		a.release()
	})
}

// agentTalk is what's heeded of what a client and the agent say: enough of the
// protocol to list the conversation, and what it's up to, while no client's
// there to.
type agentTalk struct {
	conversation string // as the agent calls it
	title        string // as the agent has it, or the first that was asked

	asked map[string]string            // the methods of what the agent has yet to answer, by the request's ID
	asks  map[string]protocol.Activity // what it waits for a client to answer
	last  string                       // how what was last asked ended: "done", "error", or "idle" if that was the user's doing
	state protocol.Activity            // as it was last
}

// agentMessage is what's read of a message, of any kind.
type agentMessage struct {
	ID     json.RawMessage
	Method string
	Error  json.RawMessage
	Params struct {
		SessionID string
		RequestID json.RawMessage
		Prompt    []struct{ Text string }
		Update    struct{ SessionUpdate, Title string }
		Meta      struct{ Title string } `json:"_meta"`
		ToolCall  struct{ Title string } // what it asks to do,
		Message   string                 // or asks
	}
	Result struct{ SessionID, StopReason string }
}

// heed reports whether a message changed what there is to list.
func (t *agentTalk) heed(from string, message []byte) bool {
	var m agentMessage
	// What isn't as it's here is no matter, such as a result that's a list.
	json.Unmarshal(message, &m)
	id, was := string(m.ID), *t
	if t.asked == nil {
		t.asked, t.asks = map[string]string{}, map[string]protocol.Activity{}
	}
	switch {
	case from == "client" && m.Method == "":
		delete(t.asks, id)
	case from == "client":
		if id != "" {
			t.asked[id] = m.Method
		}
		switch m.Method {
		case "session/new":
			t.conversation, t.title, t.last = "", "", ""
		case "session/load":
			t.conversation, t.title, t.last = m.Params.SessionID, m.Params.Meta.Title, ""
		case "session/prompt":
			for _, p := range m.Params.Prompt {
				if t.title == "" && !strings.HasPrefix(p.Text, "<context ") { // which is a file
					t.title, _, _ = strings.Cut(p.Text, "\n")
				}
			}
		}
	case m.Method == "session/update":
		if m.Params.Update.SessionUpdate == "session_info_update" && m.Params.SessionID == t.conversation {
			t.title = cmp.Or(m.Params.Update.Title, t.title)
		}
	case m.Method == "$/cancel_request":
		delete(t.asks, string(m.Params.RequestID))
	case m.Method != "" && id != "":
		asks := protocol.Activity{State: "blocked", Kind: "question", Text: m.Params.Message}
		if m.Method == "session/request_permission" {
			asks.Kind, asks.Text = "permission", m.Params.ToolCall.Title
		}
		t.asks[id] = asks
	case m.Method == "":
		switch t.asked[id] {
		case "session/new":
			t.conversation = m.Result.SessionID
		case "session/prompt":
			clear(t.asks)
			switch {
			case m.Error != nil:
				t.last = "error"
			case m.Result.StopReason == "cancelled":
				t.last = "idle"
			default:
				t.last = "done"
			}
		}
		delete(t.asked, id)
	}
	now := t.now()
	if now.Since = t.state.Since; now != t.state {
		now.Since = time.Now().UnixMilli()
		t.state = now
	}
	return t.conversation != was.conversation || t.title != was.title || t.state != was.state
}

// now is what it's up to, but for since when. Of all it asks, one will do.
func (t *agentTalk) now() protocol.Activity {
	if len(t.asks) > 0 {
		return t.asks[slices.Min(slices.Collect(maps.Keys(t.asks)))]
	}
	for _, method := range t.asked {
		if method == "session/prompt" {
			return protocol.Activity{State: "working"}
		}
	}
	return protocol.Activity{State: cmp.Or(t.last, "idle")}
}

func (t *agentTalk) activity() protocol.Activity {
	if t.state.State == "" {
		return protocol.Activity{State: "idle"}
	}
	return t.state
}

// isAside reports whether a message is a client's own request, or the answer to
// one, which isn't of the conversation, and so isn't kept: its ID starts with ~.
func isAside(message []byte) bool {
	if !bytes.Contains(message, []byte(`"id":"~`)) {
		return false
	}
	var m agentMessage
	json.Unmarshal(message, &m)
	return bytes.HasPrefix(m.ID, []byte(`"~`))
}

// A lineWriter has each line that's written to it heard.
type lineWriter struct {
	heard func(line []byte)
	part  []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	for rest := p; ; {
		line, after, whole := bytes.Cut(rest, []byte("\n"))
		w.part = append(w.part, line...)
		if !whole {
			return len(p), nil
		}
		w.heard(w.part)
		w.part = nil // it may be kept
		rest = after
	}
}

// lastSaid keeps the end of what's written to it.
type lastSaid string

func (l *lastSaid) Write(p []byte) (int, error) {
	const most = 1000
	*l += lastSaid(p)
	if len(*l) > most {
		*l = (*l)[len(*l)-most:]
	}
	return len(p), nil
}
