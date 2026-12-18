package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// protocolVersion is the launcher's protocol with its server: the lines it
// writes (handshake, windowReport), the flags it's run with, and its stdin
// closing as the launcher goes. A launcher and a server on two machines
// may be of different versions; they must agree on this.
const protocolVersion = 1

// handshake is the server's first line: where it listens, and the token
// its windows need.
type handshake struct {
	Console int    `json:"console"` // protocolVersion
	Addr    string `json:"addr"`
	Token   string `json:"token"`
}

// windowReport is the window's place, as it changes, for the next window.
type windowReport struct {
	Window Bounds `json:"window"`
}

// launch runs the launcher (-app): a server, here or over ssh; a window for
// it; and the launcher's life is the server's, whose is the window's. It
// returns the exit status.
func launch() int {
	log.SetFlags(0)
	cmd, local, err := serverCommand()
	if err != nil {
		return failed(err)
	}
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	// What it says goes on to ours, and the last of it explains a failure.
	var said tail
	cmd.Stderr = io.MultiWriter(os.Stderr, &said)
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
	var hs handshake
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &hs) != nil || hs.Token == "" {
		cmd.Wait()
		return failed(fmt.Errorf("the console didn't start%s", said.String()))
	}
	if hs.Console != protocolVersion {
		stdin.Close()
		cmd.Wait()
		return failed(fmt.Errorf("the console there speaks version %d of the launcher's protocol, and this one %d: update the older", hs.Console, protocolVersion))
	}
	where := hs.Addr
	if local != "" {
		where = local
	}
	url := fmt.Sprintf("http://%s/#token=%s&app", where, hs.Token)
	if b, ok := loadWindow(); ok {
		url += "&window=" + b.String()
	}
	log.Printf("Open %s", url)
	openWindow(url)

	for lines.Scan() {
		var r windowReport
		if json.Unmarshal(lines.Bytes(), &r) == nil && r.Window.valid() {
			if err := saveWindow(r.Window); err != nil {
				log.Println("keeping the window's place:", err)
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		return 1
	}
	return 0
}

// serverCommand is the command that runs the server, and, for one on
// another machine, the address here that's tunneled to it.
func serverCommand() (cmd *exec.Cmd, local string, err error) {
	if *sshHost == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, "", err
		}
		return exec.Command(exe, serverArgs("addr", "web_dir")...), "", nil
	}
	// The window connects here; ssh forwards each connection to the
	// server's socket there, which it can make and only this user can use.
	port, err := freePort()
	if err != nil {
		return nil, "", err
	}
	socket := "/tmp/console-" + randomName() + ".sock"
	remote, err := remoteConsole(*sshHost)
	if err != nil {
		return nil, "", err
	}
	line := shellQuote(remote) + " " + strings.Join(quoteAll(serverArgs()), " ") + " -addr " + shellQuote("unix:"+socket)
	local = fmt.Sprintf("127.0.0.1:%d", port)
	return exec.Command("ssh", "-o", "ExitOnForwardFailure=yes", "-L", local+":"+socket, *sshHost, line), local, nil
}

// serverArgs are the server's flags: -serve, and those given to the
// launcher that go to the server (-dir, -shell, and also these).
func serverArgs(also ...string) []string {
	args := []string{"-serve"}
	pass := append([]string{"dir", "shell"}, also...)
	flag.Visit(func(f *flag.Flag) {
		for _, name := range pass {
			if f.Name == name {
				args = append(args, "-"+f.Name+"="+f.Value.String())
			}
		}
	})
	return args
}

// remoteConsole is the console command to run on host: this very binary,
// copied there once, if host can run it (the same OS and architecture), so
// the two are always the same version; or else the console on its PATH.
func remoteConsole(host string) (string, error) {
	if *sshCmd != "" {
		return *sshCmd, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "console", nil
	}
	key, err := fileKey(exe)
	if err != nil {
		return "console", nil
	}
	// Relative to the home directory, where ssh runs commands. In sh,
	// whatever the user's shell: fish and others read sh's syntax ill.
	path := ".cache/raggedy-console/" + key + "/console"
	out, err := sshOutput(host, nil, `sh -c 'uname -sm; if test -x `+path+`; then echo have; fi'`)
	if err != nil {
		return "", fmt.Errorf("ssh %s: %v", host, err)
	}
	fields := strings.Fields(out)
	if len(fields) < 2 || goos(fields[0]) != runtime.GOOS || goarch(fields[1]) != runtime.GOARCH {
		log.Printf("%s runs %s, and this console %s/%s: running the console installed there", host, strings.Join(fields[:min(2, len(fields))], " "), runtime.GOOS, runtime.GOARCH)
		return "console", nil
	}
	if len(fields) > 2 && fields[2] == "have" {
		return path, nil
	}
	log.Printf("copying the console to %s:%s", host, path)
	f, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	defer f.Close()
	dir := path[:strings.LastIndexByte(path, '/')]
	if _, err := sshOutput(host, f, `sh -c 'mkdir -p `+dir+` && cat > `+path+`.$$ && chmod 755 `+path+`.$$ && mv `+path+`.$$ `+path+`'`); err != nil {
		return "", fmt.Errorf("copying the console to %s: %v", host, err)
	}
	return path, nil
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
