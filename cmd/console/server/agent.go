package server

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// defaultAgent is the coding agent run if no other is asked for: Claude's,
// from npm's @agentclientprotocol/claude-agent-acp.
const defaultAgent = "claude-agent-acp"

// An agent ends as its client goes, or soon is made to: before the mux ends,
// a second after its connection does.
const agentGrace = 500 * time.Millisecond

// serveAgent runs a coding agent for one client, in dir: a program that speaks
// the Agent Client Protocol, JSON-RPC, a message a line, on its stdin and stdout,
// which in and out are, after "agent", which says it has started. What's said
// is between it and the client. If it fails, an error follows.
//
// command is a line of shell, for the user's login shell, which has the $PATH
// that their startup files set: over ssh, this process hasn't.
func serveAgent(command, dir string, in io.Reader, out io.Writer) {
	command = cmp.Or(command, defaultAgent)
	cmd := exec.Command(cmp.Or(os.Getenv("SHELL"), "sh"), "-l", "-c", command)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // to end with all it runs
	cmd.WaitDelay = time.Second
	var said lastSaid
	cmd.Stdout, cmd.Stderr = out, io.MultiWriter(log.Writer(), &said)
	stdin, err := cmd.StdinPipe()
	if err == nil {
		// Before it can say anything itself.
		io.WriteString(out, message("agent"))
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
	case exit.ExitCode() == 127: // a shell's, for what it can't find
		say(out, protocol.Error{Message: fmt.Sprintf("There’s no %s on this host.", strings.Fields(command)[0])})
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
