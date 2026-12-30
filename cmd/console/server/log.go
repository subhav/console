package server

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/raggedy/console/cmd/console/session"
	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A session's log is its commands; or one of them, with its output.
type sessionLog struct {
	Commands []protocol.Command
	Output   string // of the one asked for
}

// logOf is a session's log, or command id's part of it: no commands, if it
// has none with that id.
func logOf(s *session.Session, id int) sessionLog {
	if id == 0 {
		return sessionLog{Commands: s.Commands()}
	}
	c, output, ok := s.Command(id)
	if !ok {
		return sessionLog{}
	}
	return sessionLog{[]protocol.Command{c}, output}
}

// Log writes to w what's been run in a session on this machine, for people and
// for programs, such as a coding agent the user has given of to: "ID", for a
// list of its commands, or "ID/COMMAND", for one and its output. It returns
// the exit status.
func Log(of string, w io.Writer) int {
	id, command, one := strings.Cut(of, "/")
	n, err := strconv.Atoi(cmp.Or(command, "0"))
	if id == "" || err != nil || one && n <= 0 {
		fmt.Fprintln(os.Stderr, "Usage: console log SESSION[/COMMAND]: console sessions lists the sessions, and console log SESSION its commands")
		return 2
	}
	log, err := readLog(id, n)
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "no session %s: it has ended, or isn't on this machine\n", id)
		return 1
	case one && len(log.Commands) == 0:
		fmt.Fprintf(os.Stderr, "session %s has no command %d, or no longer remembers it\n", id, n)
		return 1
	case one:
		c := log.Commands[0]
		fmt.Fprintf(w, "In %s, %s ago; %s:\n\n$ %s\n", c.Dir, ago(time.Since(time.UnixMilli(c.Started))), status(c), c.Command)
		if log.Output != "" {
			fmt.Fprintln(w, log.Output)
		}
		return 0
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "COMMAND\tSTATUS\tWHEN\tFOLDER\t")
	for _, c := range log.Commands {
		line, more, _ := strings.Cut(c.Command, "\n")
		if more != "" {
			line += " …"
		}
		fmt.Fprintf(tw, "%s/%d\t%s\t%s ago\t%s\t%s\n", id, c.ID, status(c), ago(time.Since(time.UnixMilli(c.Started))), c.Dir, line)
	}
	tw.Flush()
	return 0
}

// status is how a command ended, if it has.
func status(c protocol.Command) string {
	switch {
	case c.Code == nil:
		return "running"
	case *c.Code == -1:
		return "not run"
	}
	return fmt.Sprintf("exit %d", *c.Code)
}

// readLog asks a session for its log.
func readLog(id string, command int) (log sessionLog, err error) {
	conn, err := dial(id)
	if err != nil {
		return log, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	fmt.Fprintf(conn, `{"type":"log","command":%d}`+"\n", command)
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return log, errors.New("it isn't answering")
	}
	return log, json.Unmarshal(line, &log)
}
