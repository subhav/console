package shell

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestTry(t *testing.T) {
	path, _ := exec.LookPath("python")
	python := "'" + strings.ReplaceAll(path, "\\", "/") + "' -c "
	for _, shell := range msysShells() {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			h := start(t, shell)
			for _, c := range []struct{ name, cmd string }{
				{"python", python + "'import time; exec(\"try:\\n  print(1111,flush=True); time.sleep(6)\\nexcept KeyboardInterrupt: print(2222,flush=True)\")'; echo after"},
				{"ps", "powershell -NoProfile -Command '1111; Start-Sleep 6'; echo after"},
				{"ping", "ping -n 7 127.0.0.1; echo after"},
				{"sleep", "echo 1111; sleep 6; echo after"},
				{"cat", "echo 1111; cat; echo after"},
				{"pipe", "echo 1111; sleep 6 | cat; echo after"},
				{"loop", map[bool]string{false: "echo 1111; while :; do :; done; echo after", true: "echo 1111; while true; end; echo after"}[strings.Contains(shell, "fish")]},
			} {
				if (c.name == "loop") && strings.Contains(shell, `cygwin64\bin\zsh`) {
					continue
				}
				for range 5 {
					id := h.begin(c.cmd)
					until(h, func(Output) bool {
						return strings.Contains(h.stdout(id), "1111") || strings.Contains(h.stdout(id), "Reply")
					})
					time.Sleep(500 * time.Millisecond)
					began := time.Now()
					h.s.Interrupt(id)
					stop := time.AfterFunc(4*time.Second, func() { h.s.Stop(id) })
					e := h.exit(id)
					stop.Stop()
					took := time.Since(began)
					fmt.Printf("TRY %s %s %d after=%v handled=%v late=%v\n", shell, c.name, e.Code, strings.Contains(e.stdout, "after"), strings.Contains(e.stdout, "2222"), took > 2*time.Second)
				}
			}
		})
	}
}
