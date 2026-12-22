package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// sshCommand runs the console on c.SSH: the console there, which it finds
// or copies there once. It returns what to do if the console there turns
// out to be too old.
func sshCommand(c Config) (command Command, advice string, err error) {
	remote, advice, err := remoteConsole(c.SSH, c.SSHConsole)
	if err != nil {
		return nil, "", err
	}
	return func(args ...string) *exec.Cmd {
		line := shellQuote(remote) + " " + strings.Join(quoteAll(args), " ")
		return exec.Command("ssh", c.SSH, line)
	}, advice, nil
}

// remoteConsole is the console command to run on host: this very binary,
// copied there once, if host can run it (the same OS and architecture), so
// the two are always the same version; or a build for host beside it, as
// console-linux-amd64 is beside a console.exe; or else the console on its
// PATH, for which it returns what to do if that's too old.
func remoteConsole(host, named string) (command, advice string, err error) {
	if named != "" {
		return named, "", nil
	}
	start := time.Now()
	out, err := sshOutput(host, nil, probe)
	if err != nil {
		return "", "", fmt.Errorf("ssh %s: %v", host, err)
	}
	log.Printf("%s said what it is in %v", host, time.Since(start).Round(time.Millisecond))
	lines := strings.Split(strings.TrimSpace(out), "\n")
	fields := strings.Fields(lines[0])
	if len(fields) < 2 || len(lines) < 2 {
		return "", "", fmt.Errorf("ssh %s: said %q", host, out)
	}
	cache, copies := lines[1], lines[2:]
	hostOS, hostArch := goos(fields[0]), goarch(fields[1])
	exe, err := os.Executable()
	if err != nil {
		return "console", "", nil
	}
	bin, ok := binaryFor(exe, hostOS, hostArch, fileExists)
	if !ok {
		name := "console-" + hostOS + "-" + hostArch
		log.Printf("%s is %s/%s, and there's no %s beside this console to copy there: running the console installed there", host, hostOS, hostArch, name)
		return "console", fmt.Sprintf("Update the console on %s, or build one for it (GOOS=%s GOARCH=%s go build -o %s ./cmd/console) and put it beside this console, to be copied there.", host, hostOS, hostArch, name), nil
	}
	key, err := fileKey(bin)
	if err != nil {
		return "", "", err
	}
	path := cache + "/" + key + "/console"
	if slices.Contains(copies, path) {
		return path, "", nil
	}
	log.Printf("copying the console to %s:%s", host, path)
	f, err := os.Open(bin)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	start = time.Now()
	if _, err := sshOutput(host, f, copyTo(path), "-C"); err != nil { // compressed: it's big
		return "", "", fmt.Errorf("copying the console to %s: %v", host, err)
	}
	log.Printf("copied it in %v", time.Since(start).Round(time.Millisecond))
	return path, "", nil
}

// probe is the first command run on a host. It says the host's OS and
// architecture; where copies of the console go there, one folder per
// build, named for its contents: raggedy-console in its cache folder
// ($XDG_CACHE_HOME, or ~/.cache); and the copies there. It's sh's, whatever
// the user's shell, which ssh runs it with: fish reads sh's ill.
//
// ssh runs a command in a shell that's not a login shell, which doesn't
// read ~/.profile, where XDG_CACHE_HOME is likely set; the console's own
// shells, login shells, do. So the probe reads it (and /etc/profile) in a
// subshell, which says only XDG_CACHE_HOME: what they write, or an error
// in them, doesn't reach the probe's output.
const probe = `sh -c 'uname -sm; d=$({ if test -r /etc/profile; then . /etc/profile; fi; if test -r "$HOME/.profile"; then . "$HOME/.profile"; fi; } </dev/null >/dev/null 2>&1; printf %s "$XDG_CACHE_HOME"); case $d in /*) ;; *) d=$HOME/.cache;; esac; d=$d/raggedy-console; echo "$d"; for c in "$d"/*/console; do if test -x "$c"; then echo "$c"; fi; done'`

// copyTo is the command that copies its input to path on a host, as an
// executable, all at once.
func copyTo(path string) string {
	return `sh -c 'mkdir -p "$(dirname "$1")" && cat > "$1.$$" && chmod 755 "$1.$$" && mv "$1.$$" "$1"' sh ` + shellQuote(path)
}

// binaryFor is a console that runs on goos/goarch: one built for it beside
// this one (exe), named console-goos-goarch; or else this one, if it does.
// This one may have a window of its own (nativeWindow), which takes more of
// a machine than a server needs.
func binaryFor(exe, goos, goarch string, exists func(string) bool) (string, bool) {
	beside := filepath.Join(filepath.Dir(exe), "console-"+goos+"-"+goarch)
	if exists(beside) {
		return beside, true
	}
	return exe, goos == runtime.GOOS && goarch == runtime.GOARCH
}

// sshOutput runs a command on host, with these options of ssh's, and returns
// its output.
func sshOutput(host string, stdin io.Reader, command string, options ...string) (string, error) {
	cmd := exec.Command("ssh", append(options, host, command)...)
	cmd.Stdin = stdin
	quiet(cmd)
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok {
		if said := strings.TrimSpace(string(exit.Stderr)); said != "" {
			return "", fmt.Errorf("%v:\n\n%s", err, said)
		}
	}
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// fileKey names a file's contents: a version for a binary, built or not.
func fileKey(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// goos and goarch are Go's names for what uname -s and -m say.
func goos(uname string) string { return strings.ToLower(uname) }

func goarch(uname string) string {
	switch uname {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	case "i386", "i686":
		return "386"
	}
	return uname
}

// shellQuote quotes s for a POSIX shell, or fish: ssh runs a command line
// in the user's shell there.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@%+=:,./-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func quoteAll(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = shellQuote(a)
	}
	return out
}
