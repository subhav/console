package launch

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
)

// sshCommand runs sessions on c.SSH: the console there, which it finds or
// copies there once, run as console -stdio with args. It returns what to do
// if the console there turns out to be too old.
func sshCommand(c Config, args []string) (command func() *exec.Cmd, advice string, err error) {
	remote, advice, err := remoteConsole(c.SSH, c.SSHConsole)
	if err != nil {
		return nil, "", err
	}
	line := shellQuote(remote) + " " + strings.Join(quoteAll(args), " ")
	return func() *exec.Cmd { return exec.Command("ssh", c.SSH, line) }, advice, nil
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
	// The host's OS and architecture, and the copies it has. Paths are
	// relative to the home directory, where ssh runs commands, and the
	// script is sh's, whatever the user's shell: fish reads sh's ill.
	out, err := sshOutput(host, nil, `sh -c 'uname -sm; for c in `+cache+`/*/console; do if test -x "$c"; then echo "$c"; fi; done'`)
	if err != nil {
		return "", "", fmt.Errorf("ssh %s: %v", host, err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	fields := strings.Fields(lines[0])
	if len(fields) < 2 {
		return "", "", fmt.Errorf("ssh %s: uname said %q", host, lines[0])
	}
	hostOS, hostArch := goos(fields[0]), goarch(fields[1])
	exe, err := os.Executable()
	if err != nil {
		return "console", "", nil
	}
	bin, ok := binaryFor(exe, hostOS, hostArch, fileExists)
	if !ok {
		name := "console-" + hostOS + "-" + hostArch
		log.Printf("%s is %s/%s, and there's no %s beside this launcher to copy there: running the console installed there", host, hostOS, hostArch, name)
		return "console", fmt.Sprintf("Update the console on %s, or build one for it (GOOS=%s GOARCH=%s go build -o %s ./cmd/console) and put it beside this launcher, to be copied there.", host, hostOS, hostArch, name), nil
	}
	key, err := fileKey(bin)
	if err != nil {
		return "", "", err
	}
	path := cache + "/" + key + "/console"
	if slices.Contains(lines[1:], path) {
		return path, "", nil
	}
	log.Printf("copying the console to %s:%s", host, path)
	f, err := os.Open(bin)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	dir := path[:strings.LastIndexByte(path, '/')]
	if _, err := sshOutput(host, f, `sh -c 'mkdir -p `+dir+` && cat > `+path+`.$$ && chmod 755 `+path+`.$$ && mv `+path+`.$$ `+path+`'`); err != nil {
		return "", "", fmt.Errorf("copying the console to %s: %v", host, err)
	}
	return path, "", nil
}

// cache is where copies of the console go on a host, under its home
// directory: one directory per build, named for its contents.
const cache = ".cache/raggedy-console"

// binaryFor is a console that runs on goos/goarch: this one (exe), or one
// built for it beside this one, named console-goos-goarch.
func binaryFor(exe, goos, goarch string, exists func(string) bool) (string, bool) {
	if goos == runtime.GOOS && goarch == runtime.GOARCH {
		return exe, true
	}
	beside := filepath.Join(filepath.Dir(exe), "console-"+goos+"-"+goarch)
	return beside, exists(beside)
}

// sshOutput runs a command on host, and returns its output.
func sshOutput(host string, stdin io.Reader, command string) (string, error) {
	cmd := exec.Command("ssh", host, command)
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
