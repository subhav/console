package shell

import (
	"fmt"
	"testing"
	"time"
)

func TestTry(t *testing.T) {
	for _, shell := range msysShells() {
		t.Run(shell, func(t *testing.T) {
			h := start(t, shell)
			for _, cmd := range []string{"sleep 3", "cat", "sleep 3 | cat", "ping -n 4 127.0.0.1", "sleep 3", "cat", "sleep 3 | cat", "ping -n 4 127.0.0.1 | cat", "bash -c 'ping -n 4 127.0.0.1'", "sleep 3"} {
				id := h.begin(cmd + "; echo after")
				time.Sleep(700 * time.Millisecond)
				fmt.Printf("TRY %s: %s\n", shell, cmd)
				h.s.Interrupt(id)
				stop := time.AfterFunc(4*time.Second, func() { h.s.Stop(id) })
				fmt.Println("   ->", h.exit(id).Code)
				stop.Stop()
			}
		})
	}
}
