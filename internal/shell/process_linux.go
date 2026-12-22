package shell

import (
	"os"
	"strconv"
	"strings"
)

// processName returns a process's command name, or "" if it's gone.
func processName(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
