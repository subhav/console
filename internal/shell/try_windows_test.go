package shell

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTry(t *testing.T) {
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			h := start(t, "bash")
			for name, cmd := range map[string]string{
				"ps":    "powershell -NoProfile -Command '\"up\"; Start-Sleep 9'; echo after",
				"slow":  "powershell -NoProfile -Command 'try { \"up\"; Start-Sleep 9 } finally { Start-Sleep -m 400; \"bye\" }'; echo after",
				"ping":  "ping -n 9 127.0.0.1; echo after",
				"cat":   "echo up; cat; echo after",
				"sleep": "echo up; sleep 9; echo after",
			} {
				for range map[string]int{"ps": 8, "slow": 3}[name] + 2 {
					id := h.begin(cmd)
					until(h, func(Output) bool {
						return strings.Contains(h.stdout(id), "up") || strings.Contains(h.stdout(id), "Reply")
					})
					time.Sleep(300 * time.Millisecond)
					began := time.Now()
					h.s.Interrupt(id)
					e := h.exit(id)
					fmt.Printf("TRY %s %d %v after=%v bye=%v\n", name, e.Code, time.Since(began).Round(time.Millisecond), strings.Contains(e.stdout, "after"), strings.Contains(e.stdout, "bye"))
				}
			}
			h.check(step{cmd: "echo alive", stdout: "alive\r\n"})
		})
	}
}
