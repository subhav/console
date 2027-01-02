package shell

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTry(t *testing.T) {
	for _, shell := range msysShells() {
		if !strings.HasSuffix(shell, "bash") && !strings.HasSuffix(shell, "bash.exe") {
			continue
		}
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			h := start(t, shell)
			for name, cmd := range map[string]string{
				"cleans":   "powershell -NoProfile -Command 'try { \"up\"; Start-Sleep 9 } finally { Start-Sleep -m 700; Set-Content cleaned yes }'; echo after",
				"survives": "powershell -NoProfile -Command '[Console]::TreatControlCAsInput = $false; Add-Type -TypeDefinition \"public class S { public static void On() { System.Console.CancelKeyPress += (o, e) => { e.Cancel = true; }; } }\"; [S]::On(); \"up\"; [Threading.Thread]::Sleep(3000); \"lived\"'; echo after",
				"python":   "python -c 'import time\ntry:\n  print(\"up\",flush=True); time.sleep(9)\nexcept KeyboardInterrupt: time.sleep(1); print(\"lived\",flush=True)'; echo after",
			} {
				if name == "python" {
					cmd = strings.ReplaceAll(cmd, "-c '", "-c $'")
				}
				for range 4 {
					h.run("rm -f cleaned")
					id := h.begin(cmd)
					until(h, func(Output) bool { return strings.Contains(h.stdout(id), "up") })
					time.Sleep(300 * time.Millisecond)
					began := time.Now()
					h.s.Interrupt(id)
					e := h.exit(id)
					took := time.Since(began).Round(time.Millisecond)
					time.Sleep(time.Second)
					cleaned := strings.Contains(h.run("cat cleaned").stdout, "yes")
					fmt.Printf("TRY %s %s %d %v after=%v lived=%v cleaned=%v\n", shell, name, e.Code, took, strings.Contains(e.stdout, "after"), strings.Contains(e.stdout, "lived"), cleaned)
				}
			}
		})
	}
}
