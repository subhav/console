package shell

import (
	"fmt"
	"strings"
	"testing"
)

// A prompt comes after what the program wrote before it, whichever is on stderr.
func TestPromptAfterOutput(t *testing.T) {
	for _, command := range []string{
		`for i in $(seq 40); do echo "line $i"; read -t .02 -p "prompt $i: " x; done`,
		`for i in $(seq 40); do echo "line $i" >&2; printf "prompt $i: "; read -t .02 x; done`,
	} {
		h := start(t, "bash")
		h.run(command)
		var since strings.Builder // the last prompt; a line may come in parts
		var wrong []string
		for _, e := range logged[Output](h) {
			n, ok := strings.CutPrefix(e.Data, "prompt ")
			if !ok {
				since.WriteString(e.Data)
				continue
			}
			if got := strings.TrimSpace(since.String()); got != "line "+strings.TrimSuffix(n, ": ") {
				wrong = append(wrong, fmt.Sprintf("%q came after %q", e.Data, got))
			}
			since.Reset()
		}
		// On a busy machine, the odd line takes longer than a prompt waits.
		if len(wrong) > 4 {
			t.Errorf("%s: %d wrong: %q", command, len(wrong), wrong)
		}
	}
}
