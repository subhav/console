package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/raggedy/console/cmd/console/host"
	"github.com/raggedy/console/cmd/console/session/protocol"
)

// defaultAgent is the coding agent run if no other is asked for: Claude's,
// from npm's @agentclientprotocol/claude-agent-acp.
const defaultAgent = "claude-agent-acp"

// installAgent is what puts it there.
const installAgent = "npm install -g @agentclientprotocol/claude-agent-acp"

// An agent ends as its client goes, or soon is made to: before the mux ends,
// a second after its connection does.
const agentGrace = 500 * time.Millisecond

// An agentHello is what a client is told as its agent starts: the folder it's
// in, and of the host, what a session's Hello says of it.
type agentHello struct {
	Type string `json:"type"` // "agent"
	Dir  string `json:"dir"`
	Home string `json:"home"`
	Host string `json:"host,omitempty"`
}

// serveAgent runs a coding agent for one client, in dir, or the nearest folder
// above it that's there: a program that speaks the Agent Client Protocol,
// JSON-RPC, a message a line, on its stdin and stdout, which in and out are,
// after an agentHello. What's said is between it and the client. If it fails, an
// error follows.
//
// command is a line of shell, for the user's login shell, which has the $PATH
// that their startup files set: over ssh, this process hasn't.
func serveAgent(command, dir string, in io.Reader, out io.Writer) {
	command = cmp.Or(command, defaultAgent)
	hello := agentHello{Type: "agent", Dir: existing(dir), Host: host.About().Name}
	hello.Home, _ = os.UserHomeDir()
	if hello.Dir == "" {
		hello.Dir, _ = os.Getwd()
	}
	cmd := exec.Command(cmp.Or(os.Getenv("SHELL"), "sh"), "-l", "-c", command)
	cmd.Dir = hello.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // to end with all it runs
	cmd.WaitDelay = time.Second
	var said lastSaid
	cmd.Stdout, cmd.Stderr = out, io.MultiWriter(log.Writer(), &said)
	stdin, err := cmd.StdinPipe()
	if err == nil {
		// Before it can say anything itself.
		json.NewEncoder(out).Encode(hello)
		err = cmd.Start()
	}
	if err != nil {
		say(out, protocol.Error{Message: err.Error()})
		return
	}
	ended := make(chan struct{})
	go func() {
		io.Copy(stdin, in)
		stdin.Close()
		select {
		case <-ended:
		case <-time.After(agentGrace):
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}()
	err = cmd.Wait()
	close(ended)
	var exit *exec.ExitError
	switch {
	case !errors.As(err, &exit):
	case exit.ExitCode() == 127: // a shell's, for what it can't find; or env's, for what runs a script
		message := fmt.Sprintf("Couldn’t find %s on this host, or what runs it:\n%s", strings.Fields(command)[0], said)
		if command == defaultAgent {
			message += "\nIt connects Claude to the console, needs Node.js on your login shell’s $PATH, and comes from npm:\n" + installAgent
		}
		say(out, protocol.Error{Message: message})
	default:
		say(out, protocol.Error{Message: strings.TrimSpace(fmt.Sprintf("%s ended: %v\n%s", strings.Fields(command)[0], err, said))})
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
