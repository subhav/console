package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/shell"
)

func TestRunStatuses(t *testing.T) {
	saved := statuses
	t.Cleanup(func() { statuses = saved })
	statuses = []source{{name: "tool", vcs: "jj", run: "mytool; echo second line"}}

	top := t.TempDir()
	bin := filepath.Join(top, "bin")
	os.MkdirAll(filepath.Join(top, "proj", ".jj"), 0o755)
	os.MkdirAll(filepath.Join(top, "proj", "sub"), 0o755)
	os.MkdirAll(bin, 0o755)
	// On the shell's PATH, not the server's.
	os.WriteFile(filepath.Join(bin, "mytool"), []byte("#!/bin/sh\necho \"  in $(basename \"$PWD\")  \"\n"), 0o755)

	s, sent := testSession(24)
	shown := func() []protocol.Shown {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			s.mu.Lock()
			var last *protocol.Status
			for _, u := range *sent {
				if u, ok := u.(protocol.Status); ok {
					last = &u
				}
			}
			s.mu.Unlock()
			if last != nil && (len(last.Status) > 0) {
				return last.Status
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("no status")
		return nil
	}
	s.events(
		shell.Ready{Dir: top},
		shell.Vars{Vars: map[string]string{"PATH": bin + ":" + os.Getenv("PATH")}},
		shell.Dir{Dir: filepath.Join(top, "proj", "sub")},
	)
	if got := shown(); len(got) != 1 || got[0].Text != "in sub" {
		t.Errorf("in proj/sub: %v", got)
	}
	// Out of the repo, it goes at once, with the update of the folder.
	s.events(shell.Dir{Dir: top})
	s.mu.Lock()
	status := (*sent)[len(*sent)-2]
	s.mu.Unlock()
	if status, ok := status.(protocol.Status); !ok || len(status.Status) != 0 {
		t.Errorf("outside: %+v", status)
	}
}
