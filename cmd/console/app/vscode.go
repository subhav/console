package app

import (
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// vsCode is VS Code's program on this machine, or "" if it's not installed.
// On Windows, what's on the PATH is a batch file, which cmd.exe would read a
// file's name again in, as part of a command: so it's the program that runs.
func vsCode() string {
	path, err := exec.LookPath("code")
	if err != nil {
		return ""
	}
	if runtime.GOOS == "windows" {
		path = filepath.Join(filepath.Dir(path), "..", "Code.exe")
		if !fileExists(path) {
			return ""
		}
	}
	return path
}

// serveVSCode opens a file on an ssh host (?host=), as path:line:column, in
// this machine's VS Code, which connects to the host itself.
func (s *server) serveVSCode(w http.ResponseWriter, r *http.Request) {
	host, file := r.URL.Query().Get("host"), body(r)
	if host == "" {
		host = s.sessions.config.SSH
	}
	if host == "" || host == thisHost || !strings.HasPrefix(file, "/") {
		http.Error(w, "only a file on an ssh host opens so", http.StatusBadRequest)
		return
	}
	if err := start(exec.Command(vsCode(), "--remote", "ssh-remote+"+host, "--goto", file)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
