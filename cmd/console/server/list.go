package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
)

// Sessions lists the sessions running on this machine, to w, for people or
// as JSON (a line, of Infos), or with kill, ends that one. It returns the
// exit status.
func Sessions(kill string, asJSON bool, w io.Writer) int {
	if kill != "" {
		conn, err := dial(kill)
		if err != nil {
			fmt.Fprintf(os.Stderr, "no session %s\n", kill)
			return 1
		}
		defer conn.Close()
		io.WriteString(conn, message("kill"))
		io.Copy(io.Discard, conn)
		return 0
	}
	dir, err := socketDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	all := running(dir)
	if asJSON {
		json.NewEncoder(w).Encode(all)
		return 0
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SESSION\tSTATE\tSHELL\tFOLDER\tRUNNING")
	home, _ := os.UserHomeDir()
	home = filepath.ToSlash(home)
	for _, i := range all {
		state := "attached"
		switch {
		case i.Closing:
			state = "closing"
		case !i.Attached:
			state = "detached " + ago(time.Since(time.UnixMilli(i.Since)))
		case i.Private:
			state = "private"
		}
		folder := i.Dir
		if home != "" && (folder == home || strings.HasPrefix(folder, home+"/")) {
			folder = "~" + folder[len(home):]
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", i.ID, state, i.Shell, folder, i.Command)
	}
	tw.Flush()
	return 0
}

// running are the sessions with sockets in dir that answer.
func running(dir string) []Info {
	all := []Info{}
	socks, _ := filepath.Glob(filepath.Join(dir, "*.sock"))
	for _, sock := range socks {
		id := strings.TrimSuffix(filepath.Base(sock), ".sock")
		conn, err := dial(id)
		if err != nil {
			// Its process is gone, as when the machine restarted: so's the
			// session.
			os.Remove(sock)
			os.Remove(logPath(dir, id))
			continue
		}
		i, err := info(conn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "session %s isn't answering\n", id)
			continue
		}
		all = append(all, i)
	}
	return all
}

// info asks a session what it's doing.
func info(conn net.Conn) (Info, error) {
	var i Info
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, message("info")); err != nil {
		return i, err
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return i, err
	}
	return i, json.Unmarshal(line, &i)
}

// ago is how long, roughly: "5s", "3m", "2h".
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh", int(d.Hours()))
}
