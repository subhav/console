package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// sshCommand runs the console on c.SSH: a copy of this very binary, if the
// host can run it (the same OS and architecture), so the two are always the
// same version; or of a build for the host beside it, as console-linux-amd64
// is beside a console.exe. If it's not there yet it says so (see absent), and
// is to be installed.
func sshCommand(c Config) *remote {
	over := func(line string) Command {
		return func(args ...string) *exec.Cmd {
			return exec.Command("ssh", c.SSH, line+" "+strings.Join(quoteAll(args), " "))
		}
	}
	if c.SSHConsole != "" {
		return &remote{run: over(shellQuote(c.SSHConsole))}
	}
	return &remote{
		run: over(runCopy(copies())),
		install: func(a absent) (*remote, error) {
			bin, ok := a.binary()
			if !ok {
				// The console on its PATH.
				name := "console-" + a.os() + "-" + a.arch()
				log.Printf("%s is %s, and there's no %s beside this console to copy there: running the console installed there", c.SSH, a.System, name)
				return &remote{run: over("console"), advice: fmt.Sprintf("Update the console on %s, or build one for it (GOOS=%s GOARCH=%s go build -o %s ./cmd/console) and put it beside this console, to be copied there.", c.SSH, a.os(), a.arch(), name)}, nil
			}
			return nil, copyConsole(c.SSH, bin, a.Cache)
		},
	}
}

// absent is what a host says that doesn't have the console: what it is, as
// uname -sm says, and the folder for copies.
type absent struct {
	Type   string // "absent"
	System string
	Cache  string
}

func (a absent) os() string { return goos(strings.Fields(a.System + " ? ?")[0]) }

func (a absent) arch() string { return goarch(strings.Fields(a.System + " ? ?")[1]) }

// binary is the console to copy there, if there's one that runs there.
func (a absent) binary() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	return binaryFor(exe, a.os(), a.arch(), fileExists)
}

// copyConsole copies a console to host, in the folder for copies there.
func copyConsole(host, bin, cache string) error {
	key, err := fileKey(bin)
	if err != nil {
		return err
	}
	path := cache + "/" + key + "/console"
	log.Printf("copying the console to %s:%s", host, path)
	f, err := os.Open(bin)
	if err != nil {
		return err
	}
	defer f.Close()
	start := time.Now()
	if _, err := sshOutput(host, f, copyTo(path), "-C"); err != nil { // compressed: it's big
		return fmt.Errorf("copying the console to %s: %v", host, err)
	}
	log.Printf("copied it in %v", time.Since(start).Round(time.Millisecond))
	return nil
}

// copies names the copy of the console for each kind of host there's one for:
// its key, by os/arch.
func copies() map[string]string {
	keys := map[string]string{}
	exe, err := os.Executable()
	if err != nil {
		return keys
	}
	add := func(system, path string) {
		if key, err := fileKey(path); err == nil {
			keys[system] = key
		}
	}
	add(runtime.GOOS+"/"+runtime.GOARCH, exe)
	beside, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "console-*-*"))
	for _, path := range beside {
		if parts := strings.Split(filepath.Base(path), "-"); len(parts) == 3 {
			add(parts[1]+"/"+parts[2], path)
		}
	}
	return keys
}

// runCopy is the command that runs the copy of the console on a host, with
// the arguments after it; or if there's none for what the host is, says so,
// as an absent. Copies are in raggedy-console in the host's cache folder
// ($XDG_CACHE_HOME, or ~/.cache), one folder per build, named for its
// contents: keys has them, by os/arch. It's all one command, as each is a
// login, which can take a while. It's sh's, whatever the user's shell, which
// ssh runs it with: fish reads sh's ill, so there's no single quote in it.
//
// ssh runs a command in a shell that's not a login shell, which doesn't
// read ~/.profile, where XDG_CACHE_HOME is likely set; the console's own
// shells, login shells, do. So this reads it (and /etc/profile) in a
// subshell, which says only XDG_CACHE_HOME: what they write, or an error
// in them, doesn't reach the output.
func runCopy(keys map[string]string) string {
	var is strings.Builder
	for _, system := range slices.Sorted(maps.Keys(keys)) {
		goos, arch, _ := strings.Cut(system, "/")
		for _, m := range machines(arch) {
			fmt.Fprintf(&is, "%s/%s) k=%s;; ", goos, m, keys[system])
		}
	}
	return `sh -c 's=$(uname -sm); k=; case $(echo "$s" | tr "A-Z " "a-z/") in ` + is.String() + `esac; ` +
		`d=$({ if test -r /etc/profile; then . /etc/profile; fi; if test -r "$HOME/.profile"; then . "$HOME/.profile"; fi; } </dev/null >/dev/null 2>&1; printf %s "$XDG_CACHE_HOME"); ` +
		`case $d in /*) ;; *) d=$HOME/.cache;; esac; d=$d/raggedy-console; ` +
		`if test -n "$k" && test -x "$d/$k/console"; then exec "$d/$k/console" "$@"; fi; ` +
		`echo "{\"type\":\"absent\",\"system\":\"$s\",\"cache\":\"$d\"}"' sh`
}

// copyTo is the command that copies its input to path on a host, as an
// executable, all at once.
func copyTo(path string) string {
	return `sh -c 'mkdir -p "$(dirname "$1")" && cat > "$1.$$" && chmod 755 "$1.$$" && mv "$1.$$" "$1"' sh ` + shellQuote(path)
}

// binaryFor is a console that runs on goos/goarch: one built for it beside
// this one (exe), named console-goos-goarch; or else this one, if it does.
// This one may have a window of its own (native.go), which takes more of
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
	for _, arch := range []string{"amd64", "arm64", "386"} {
		if slices.Contains(machines(arch), uname) {
			return arch
		}
	}
	return uname
}

// machines are what uname -m says of one of Go's architectures.
func machines(goarch string) []string {
	switch goarch {
	case "amd64":
		return []string{"x86_64", "amd64"}
	case "arm64":
		return []string{"aarch64", "arm64"}
	case "386":
		return []string{"i386", "i686"}
	}
	return []string{goarch}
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
