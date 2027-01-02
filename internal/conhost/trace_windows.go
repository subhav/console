package conhost

import (
	"fmt"
	"os"
	"time"
)

func trace(format string, args ...any) {
	if os.Getenv("CONHOST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "TRACE %s "+format+"\n", append([]any{time.Now().Format("05.000")}, args...)...)
	}
}
