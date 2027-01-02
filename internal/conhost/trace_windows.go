package conhost

import (
	"fmt"
	"os"
	"time"
)

func (h *host) trace(format string, args ...any) {
	if os.Getenv("CONHOST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "TRACE %p %s "+format+"\n", append([]any{h, time.Now().Format("05.000")}, args...)...)
	}
}
