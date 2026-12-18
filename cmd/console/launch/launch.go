// Package launch opens a window for a console server, here or on another
// machine: it runs the server (console -serve) as a child, directly or
// over ssh, opens the window here, keeps its place, and exits with it.
//
// The server says how to reach it, and reports the window's place, in lines
// of JSON on its stdout (Handshake, WindowReport), and exits when its stdin
// closes: so whatever runs a command can run the server.
package launch

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ProtocolVersion is the launcher's protocol with its server: the lines it
// writes (Handshake, WindowReport), the flags it's run with, and its stdin
// closing as the launcher goes. A launcher and a server on two machines
// may be of different versions; they must agree on this.
const ProtocolVersion = 1

// Handshake is the server's first line: where it listens, and the token
// its windows need.
type Handshake struct {
	Console int    `json:"console"` // ProtocolVersion
	Addr    string `json:"addr"`
	Token   string `json:"token"`
}

// WindowReport is the window's place, as it changes, for the next window.
type WindowReport struct {
	Window Bounds `json:"window"`
}

// Config says which server to run, and where.
type Config struct {
	// Args are the server's flags, after -serve: -dir and -shell, and,
	// for one here, -addr and -web_dir.
	Args []string
	// SSH is the host to run the server on, over ssh, if not here.
	SSH string
	// SSHConsole is the console command there, if it's not to be copied.
	SSHConsole string
	// WSL is for a server in WSL, from Windows: which is the default for
	// a launcher on Windows, which can't run one itself.
	WSL bool
	// Distro is the WSL distribution, or "" for the default.
	Distro string
	// WindowFile is where the window's place is kept, or "" for the
	// user's config directory.
	WindowFile string
}

// Run runs the launcher: a server, a window for it, and the launcher's
// life is the server's, whose is the window's. It returns the exit status.
func Run(c Config) int {
	log.SetFlags(0)
	if c.WindowFile == "" {
		c.WindowFile = defaultWindowFile()
	}
	cmd, local, err := serverCommand(c)
	if err != nil {
		return failed(err)
	}
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	// What it says goes on to ours, and the last of it explains a failure.
	var said tail
	cmd.Stderr = io.MultiWriter(logTo(), &said)
	quiet(cmd)
	if err := cmd.Start(); err != nil {
		return failed(err)
	}
	// The server exits as its stdin closes: as the launcher does, however.
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		<-sig
		stdin.Close()
	}()

	lines := bufio.NewScanner(stdout)
	var hs Handshake
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &hs) != nil || hs.Token == "" {
		cmd.Wait()
		if tooOld != "" && strings.Contains(said.String(), "-serve") {
			return failed(fmt.Errorf("The console there is older than this launcher: it can't be its server (console -serve). %s", tooOld))
		}
		return failed(fmt.Errorf("the console didn't start%s", said.String()))
	}
	if hs.Console != ProtocolVersion {
		stdin.Close()
		cmd.Wait()
		return failed(fmt.Errorf("the console there speaks version %d of the launcher's protocol, and this one %d: update the older", hs.Console, ProtocolVersion))
	}
	where := hs.Addr
	if local != "" {
		where = local
	}
	// Before a window that would only say it can't connect.
	if conn, err := net.DialTimeout("tcp", where, 5*time.Second); err != nil {
		stdin.Close()
		cmd.Wait()
		if c.WSL || runtime.GOOS == "windows" {
			return failed(fmt.Errorf("The console started in WSL, but Windows can't reach it at %s (%v). Is localhostForwarding off in .wslconfig?", where, err))
		}
		return failed(fmt.Errorf("the console started, but can't be reached at %s: %v", where, err))
	} else {
		conn.Close()
	}
	// The server's reports, until it exits.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for lines.Scan() {
			var r WindowReport
			if json.Unmarshal(lines.Bytes(), &r) == nil && r.Window.valid() {
				if err := saveWindow(c.WindowFile, r.Window); err != nil {
					log.Println("keeping the window's place:", err)
				}
			}
		}
	}()
	page := fmt.Sprintf("http://%s/#token=%s", where, hs.Token)
	if nativeWindow(page, c.WindowFile, done) {
		// The window has gone, so the server goes too.
		log.Print("the window has closed: stopping the server")
		stdin.Close()
	} else {
		url := page + "&app"
		if b, ok := loadWindow(c.WindowFile); ok {
			url += "&window=" + b.String()
		}
		log.Printf("Open %s", url)
		openWindow(url)
	}
	<-done
	log.Print("the server has exited")
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		return 1
	}
	return 0
}

// tooOld says what to do if the console on the host, not this one, turns
// out to be too old to be a launcher's server.
var tooOld string

// serverCommand is the command that runs the server, and, for one on
// another machine, the address here that's tunneled to it.
func serverCommand(c Config) (cmd *exec.Cmd, local string, err error) {
	args := append([]string{"-serve"}, c.Args...)
	exe, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	switch {
	case c.SSH != "":
		return sshCommand(c, args)
	case c.WSL || runtime.GOOS == "windows":
		return wslCommand(c.Distro, exe, args), "", nil
	}
	return exec.Command(exe, args...), "", nil
}

// wslCommand runs the server in WSL, from Windows: the Linux build beside
// this one (console-linux-amd64 beside console.exe), where it is, so the two
// are the same version; or else the console on the PATH of a login shell.
// The window connects to it where it says it listens: WSL forwards ports
// on its localhost to Windows'. Run with -e, its arguments reach Linux as
// they are, with no shell between to read them again.
func wslCommand(distro, exe string, args []string) *exec.Cmd {
	wsl := []string{"--cd", "~", "-e", "sh"}
	if distro != "" {
		wsl = append([]string{"-d", distro}, wsl...)
	}
	if bin, ok := binaryFor(exe, "linux", runtime.GOARCH, fileExists); ok {
		wsl = append(wsl, "-c", `c=$(wslpath -u "$1") && shift && exec "$c" "$@"`, "sh", bin)
	} else {
		log.Printf("no console-linux-%s beside this launcher: running the console installed in WSL", runtime.GOARCH)
		tooOld = fmt.Sprintf("Update the console in WSL, or build one (GOOS=linux GOARCH=%s go build -o console-linux-%[1]s ./cmd/console) and put it beside this launcher.", runtime.GOARCH)
		wsl = append(wsl, "-lc", `exec console "$@"`, "sh")
	}
	return exec.Command("wsl.exe", append(wsl, args...)...)
}

// sshCommand runs the server on c.SSH, and returns the address here that
// ssh tunnels to it.
func sshCommand(c Config, args []string) (cmd *exec.Cmd, local string, err error) {
	// The window connects here; ssh forwards each connection to the
	// server's socket there, which it can make and only this user can use.
	port, err := freePort()
	if err != nil {
		return nil, "", err
	}
	socket := "/tmp/console-" + randomName() + ".sock"
	remote, advice, err := remoteConsole(c.SSH, c.SSHConsole)
	if err != nil {
		return nil, "", err
	}
	tooOld = advice
	line := shellQuote(remote) + " " + strings.Join(quoteAll(args), " ") + " -addr " + shellQuote("unix:"+socket)
	local = fmt.Sprintf("127.0.0.1:%d", port)
	return exec.Command("ssh", "-o", "ExitOnForwardFailure=yes", "-L", local+":"+socket, c.SSH, line), local, nil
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
	var stderr tail
	cmd.Stderr = &stderr
	quiet(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%v%s", err, stderr.String())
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

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func randomName() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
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

// tail keeps the last few lines written to it.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4096 {
		t.buf = t.buf[len(t.buf)-4096:]
	}
	return len(p), nil
}

// String is the lines kept, after a colon, or "".
func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := strings.TrimSpace(string(t.buf))
	if s == "" {
		return ""
	}
	return ":\n\n" + s
}

// failed reports an error, and returns the exit status. With no terminal
// to say it in, as from a shortcut, it says it in a window.
func failed(err error) int {
	log.Print(err)
	if !terminal(os.Stderr) {
		showError(err.Error())
	}
	return 1
}

// logTo is where the launcher's log, and its server's, go: stderr, or for
// console.exe with no terminal, which has no stderr, a file in its cache
// directory, launcher.log, with the time of each line. Begun anew once big.
func logTo() io.Writer {
	if runtime.GOOS != "windows" || terminal(os.Stderr) {
		return os.Stderr
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return io.Discard
	}
	path := filepath.Join(dir, "raggedy-console", "launcher.log")
	os.MkdirAll(filepath.Dir(path), 0o755)
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return io.Discard
	}
	log.SetOutput(f)
	log.SetFlags(log.Ltime | log.Lmicroseconds)
	return f
}

func terminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// showError opens a window that says what went wrong, and waits for it to
// load, for up to a minute.
func showError(msg string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	defer ln.Close()
	served := make(chan struct{}, 1)
	page := []byte(`<!DOCTYPE html><meta charset="utf-8"><title>Console</title>` +
		`<style>body{font:14px/1.5 system-ui,sans-serif;margin:2em;color:#ddd;background:#1e1e1e}pre{white-space:pre-wrap}</style>` +
		`<h3>The console couldn't open</h3><pre>` + html.EscapeString(msg) + `</pre>`)
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(page)
		select {
		case served <- struct{}{}:
		default:
		}
	}))
	if !openWindow("http://" + ln.Addr().String() + "/") {
		return
	}
	select {
	case <-served:
		time.Sleep(time.Second) // for the rest of the page
	case <-time.After(time.Minute):
	}
}
