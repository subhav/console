package app

import (
	"bytes"
	"compress/gzip"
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
)

// sshCommand runs the console on c.SSH: a copy of this very binary, if the
// host can run it (the same OS and architecture), so the two are always the
// same version; or of a build for the host beside it, as console-linux-amd64
// is beside a console.exe. If it's not there yet it says so (see absent), and
// is to be sent.
func sshCommand(c Config) *remote {
	over := func(line string) Command {
		return func(args ...string) *exec.Cmd {
			return exec.Command("ssh", c.SSH, line+" "+strings.Join(quoteAll(args), " "))
		}
	}
	if c.SSHConsole != "" {
		return &remote{run: over(shellQuote(c.SSHConsole))}
	}
	return &remote{run: over(runCopy(copies())), send: func(a absent, to io.Writer) (advice string, err error) {
		bin, ok := a.binary()
		if !ok {
			name := "console-" + a.os() + "-" + a.arch()
			log.Printf("%s is %s, and there's no %s beside this console to copy there: running the console installed there", c.SSH, a.System, name)
			_, err := io.WriteString(to, "0 -\n")
			return fmt.Sprintf("Build one for %s (GOOS=%s GOARCH=%s go build -o %s ./cmd/console), and put it beside this one, to be copied there.", c.SSH, a.os(), a.arch(), name), err
		}
		return "", sendConsole(bin, c.SSH+":"+a.Cache, to)
	}}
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

// sendConsole sends a console, for runCopy to put in where's folder for it and
// run: a line with its compressed size, and its key, and then that much.
func sendConsole(bin, where string, to io.Writer) error {
	key, err := fileKey(bin)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(bin)
	if err != nil {
		return err
	}
	var packed bytes.Buffer
	z, _ := gzip.NewWriterLevel(&packed, gzip.BestSpeed)
	z.Write(data)
	z.Close()
	log.Printf("copying the console to %s/%s/console: %.1f MB", where, key, float64(packed.Len())/1e6)
	fmt.Fprintf(to, "%d %s\n", packed.Len(), key)
	_, err = packed.WriteTo(to)
	return err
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
// the arguments after it. If there's none for what the host is, it says so, as
// an absent, and reads one from its input (see sendConsole), all put in place
// at once; or 0 for its size, to run the console on its PATH. Copies are in
// raggedy-console in the host's cache folder ($XDG_CACHE_HOME, or ~/.cache),
// one folder per build, named for its contents: keys has them, by os/arch.
//
// Where that can't be written, or is full, or has no programs run from it, it
// says it's absent again, for a copy in the user's folder for sessions' sockets
// (socketDir, in cmd/console/server/dir.go), in the temporary folder. As anyone
// can make a folder there, it's only used if it's the user's.
//
// It's all one command, as each is a login, which can take seconds. It's sh's,
// whatever the user's shell, which ssh runs it with: fish reads sh's ill, so
// there's no single quote in it.
//
// ssh runs a command in a shell that's not a login shell, which doesn't
// read ~/.profile, where XDG_CACHE_HOME is likely set; the console's own
// shells, login shells, do. So this reads it (and /etc/profile) in a
// subshell, which says only XDG_CACHE_HOME: what they write, or an error
// in them, doesn't reach the output. Its own variables are named rc_*: one
// of the environment's would be changed for the console, and its sessions.
func runCopy(keys map[string]string) string {
	var is strings.Builder
	for _, system := range slices.Sorted(maps.Keys(keys)) {
		goos, arch, _ := strings.Cut(system, "/")
		for _, m := range machines(arch) {
			fmt.Fprintf(&is, "%s/%s) rc_key=%s;; ", goos, m, keys[system])
		}
	}
	return `sh -c 'rc_system=$(uname -sm); rc_key=; case $(echo "$rc_system" | tr "A-Z " "a-z/") in ` + is.String() + `esac; ` +
		`rc_dir=$({ if test -r /etc/profile; then . /etc/profile; fi; if test -r "$HOME/.profile"; then . "$HOME/.profile"; fi; } </dev/null >/dev/null 2>&1; printf %s "$XDG_CACHE_HOME"); ` +
		`case $rc_dir in /*) ;; *) rc_dir=$HOME/.cache;; esac; rc_cache=$rc_dir/raggedy-console; rc_tmp=${TMPDIR:-/tmp}/raggedy-console-$(id -u); ` +
		`rc_ours() { test "$rc_dir" != "$rc_tmp" || { test -O "$rc_dir" && ! test -L "$rc_dir"; }; }; ` +
		`if test -n "$rc_key"; then for rc_dir in "$rc_cache" "$rc_tmp"; do if test -x "$rc_dir/$rc_key/console" && rc_ours; then exec "$rc_dir/$rc_key/console" "$@"; fi; done; fi; ` +
		`for rc_dir in "$rc_cache" "$rc_tmp"; do echo "{\"type\":\"absent\",\"system\":\"$rc_system\",\"cache\":\"$rc_dir\"}"; ` +
		`read -r rc_size rc_key || exit 1; if test "$rc_size" = 0; then exec console "$@"; fi; ` +
		`rc_copy=$rc_dir/$rc_key/console; if test "$rc_dir" = "$rc_tmp"; then mkdir -m 700 "$rc_dir"; fi 2>/dev/null; ` +
		// What's not read of it, once that fails, mustn't be taken for what's
		// next. Then it's tried, as BusyBox's test -x is true of one on a file
		// system mounted noexec (126: it can't be run).
		`head -c "$rc_size" | { rc_ours && mkdir -p "$rc_dir/$rc_key" && gzip -dc > "$rc_copy.$$" && chmod 755 "$rc_copy.$$" && mv "$rc_copy.$$" "$rc_copy"; cat > /dev/null; }; ` +
		`if test -x "$rc_copy" && rc_ours; then "$rc_copy" -h </dev/null >/dev/null 2>&1; test $? = 126 || exec "$rc_copy" "$@"; fi; rm -f "$rc_copy.$$" "$rc_copy" 2>/dev/null; done; ` +
		`echo "the console could not be copied to $rc_cache or $rc_tmp, or not run there" >&2; exit 1' sh`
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
	for _, arch := range []string{"amd64", "arm64", "386", "arm"} {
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
	case "arm":
		return []string{"armv6l", "armv7l", "armv8l"}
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
