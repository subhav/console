package shell

import (
	"bufio"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// Oils' shells, osh and ysh, have a headless mode for programs like this
// one: they evaluate code sent over a socket, each time with the descriptors
// sent along as its stdin, stdout and stderr (FANOS: see
// https://oils.pub/release/latest/doc/headless.html). So Go is the command
// server here, but for a few functions in server.osh or server.ysh.
//
// Headless, they have no job control: a command shares the shell's process
// group, so ^C reaches background jobs too, and what runs has no name.

//go:embed server.osh server.ysh
var oilsScripts embed.FS

// oilsDriver is osh or ysh serving a session.
type oilsDriver struct {
	baseDriver
	kind string // "osh" or "ysh"
	with launch // with the channel's files kept open here
	null *os.File
	conn *net.UnixConn
	in   *bufio.Reader // replies on conn

	// Used by serve alone.
	state      oilsState
	prev, next []string // directories (see Session.Move)
	history    []string

	// mu guards an interrupt's timing: see interrupt.
	mu      sync.Mutex
	running *evaluation
	early   bool // interrupted before the command was sent
}

// oilsState is what __rc_state says.
type oilsState struct {
	status, pwd, histfile string
	vars                  []string
}

// launch is the shell, to serve over a socket, its stdin and stdout.
// Descriptor 3 is the terminal, to be its controlling terminal; serve
// closes it. (-i because ysh, if it isn't interactive, exits on an undefined
// variable.) It doesn't run startup files: they'd write to the socket.
func (o *oilsDriver) launch(l launch) (*exec.Cmd, error) {
	o.with = l
	var err error
	if o.with.channel, err = l.channel.dup(); err != nil {
		return nil, err
	}
	if o.null, err = os.OpenFile(os.DevNull, os.O_RDWR, 0); err != nil {
		return nil, err
	}
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(fds[0])
	unix.CloseOnExec(fds[1])
	ours, theirs := os.NewFile(uintptr(fds[0]), "fanos"), os.NewFile(uintptr(fds[1]), "fanos")
	defer ours.Close()
	conn, err := net.FileConn(ours) // a duplicate
	if err != nil {
		return nil, err
	}
	o.conn = conn.(*net.UnixConn)
	o.in = bufio.NewReader(o.conn)

	cmd := exec.Command(l.path, "-i", "--headless", "--norc")
	cmd.Stdin, cmd.Stdout = theirs, theirs // stderr, its log of the protocol, goes
	cmd.ExtraFiles = []*os.File{l.tty}
	cmd.Env = l.env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 3}
	go o.serve()
	return cmd, nil
}

// dup duplicates its files.
func (c channel) dup() (channel, error) {
	var errs []error
	dup := func(f *os.File) *os.File {
		f, err := dupFile(f)
		errs = append(errs, err)
		return f
	}
	d := channel{dup(c.tty), dup(c.requests), dup(c.responses), dup(c.stderr)}
	return d, errors.Join(errs...)
}

// jobControl: headless, there's none.
func (*oilsDriver) jobControl() bool { return false }

// serve reads requests, as send and run write them, until there are no more,
// or the shell exits.
func (o *oilsDriver) serve() {
	defer o.with.channel.close()
	defer o.null.Close()
	defer o.conn.Close()
	if err := o.start(); err != nil {
		return
	}
	in := &responses{r: bufio.NewReader(o.with.requests)}
	for {
		request := in.fields()
		if in.err != nil {
			// With the last command's status, as at a prompt.
			o.eval("exit $__rc_status", o.with.tty, o.with.tty, o.with.stderr)
			return
		}
		var err error
		switch request[0] {
		case "run":
			err = o.command(request[1], request[2])
		case "history":
			o.s.emit(Event{Kind: History, Entries: slices.Clone(o.history)})
		case "dir":
			if filepath.IsAbs(request[1]) {
				err = o.goTo(request[1])
			} else {
				err = o.move(request[1] == "prev")
			}
		case "variables":
			err = o.variables()
		case "complete":
			req, _ := strconv.Atoi(request[1])
			err = o.completions(req, request[2])
		}
		if err != nil {
			return
		}
	}
}

// start defines server.osh's functions and runs the user's startup files, as
// the shell does itself before a prompt.
func (o *oilsDriver) start() error {
	name := "server." + o.kind
	script, err := oilsScripts.ReadFile(name)
	if err != nil {
		return err
	}
	file, err := o.with.writeFile(name, string(script))
	if err != nil {
		return err
	}
	tty := o.with.tty
	config := filepath.Join(o.home(), ".config/oils", o.kind+"rc")
	files, _ := filepath.Glob(config + ".d/*")
	for _, f := range append([]string{file, config}, files...) {
		if _, err := os.Stat(f); err != nil {
			continue
		}
		if err := o.eval("source "+o.quote(f), tty, tty, tty); err != nil {
			return err
		}
	}
	if err := o.eval("exec 3>&-", tty, tty, tty); err != nil {
		return err
	}
	if err := o.ask(""); err != nil {
		return err
	}
	if b, err := os.ReadFile(o.histfile()); err == nil {
		o.history = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		o.history = o.history[max(0, len(o.history)-maxItems):]
	}
	return o.respond("ready", o.state.pwd)
}

func (o *oilsDriver) home() string {
	for _, kv := range slices.Backward(o.with.env) {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			return v
		}
	}
	return ""
}

// histfile is the shell's history file.
func (o *oilsDriver) histfile() string {
	if o.state.histfile != "" {
		return o.state.histfile
	}
	return filepath.Join(o.home(), ".local/share/oils", o.kind+"_history")
}

// respond sends a response, and Options.Vars after it.
func (o *oilsDriver) respond(fields ...string) error {
	last := func(dirs []string) string { return strings.Join(dirs[max(0, len(dirs)-1):], "") }
	fields = append(append(fields, "vars", last(o.prev), last(o.next)), o.state.vars...)
	_, err := io.WriteString(o.with.responses, strings.Join(fields, "\x00")+"\x00")
	return err
}

// command runs command id.
func (o *oilsDriver) command(id, command string) error {
	mark := func(what string) {
		m := marker(what, o.with.nonce, id)
		io.WriteString(o.with.tty, m)
		io.WriteString(o.with.stderr, m)
	}
	mark("start")
	o.remember(command)
	from := o.state.pwd
	if err := o.ask(command); err != nil {
		return err
	}
	o.movedFrom(from)
	mark("done")
	return o.respond("done", id, o.state.status, o.state.pwd)
}

// movedFrom notes that the shell left dir, if it did, which clears the ones
// ahead.
func (o *oilsDriver) movedFrom(dir string) {
	if o.state.pwd != dir {
		o.prev, o.next = append(o.prev, dir), nil
	}
}

// remember adds a command to history, in memory and the shell's file: not one
// that starts with a space, which keeps it out, as in fish. (Oils' shells have
// no setting for that, as bash and zsh do.)
func (o *oilsDriver) remember(command string) {
	if strings.TrimSpace(command) == "" || command[0] == ' ' {
		return
	}
	o.history = append(o.history, command)
	file := o.histfile()
	os.MkdirAll(filepath.Dir(file), 0o755)
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	io.WriteString(f, command+"\n")
}

// move goes to the last directory left, or forward again, passing over ones
// it can't go to.
func (o *oilsDriver) move(back bool) error {
	from, to := &o.next, &o.prev
	if back {
		from, to = to, from
	}
	for start := o.state.pwd; len(*from) > 0 && o.state.pwd == start; {
		last := len(*from) - 1
		dir := (*from)[last]
		*from = (*from)[:last]
		if _, err := o.query("__rc_cd " + o.quote(dir)); err != nil {
			return err
		}
		if err := o.ask(""); err != nil {
			return err
		}
		if o.state.pwd != start {
			*to = append(*to, start)
		}
	}
	return o.respond("dir", o.state.pwd)
}

// goTo goes to a folder, as cd does, if it can.
func (o *oilsDriver) goTo(dir string) error {
	from := o.state.pwd
	if _, err := o.query("__rc_cd " + o.quote(dir)); err != nil {
		return err
	}
	if err := o.ask(""); err != nil {
		return err
	}
	o.movedFrom(from)
	return o.respond("dir", o.state.pwd)
}

// variables sends the shell's environment, as programs it runs get it: its
// other variables it lists only as code.
func (o *oilsDriver) variables() error {
	out, err := o.query("env -0")
	if err != nil {
		return err
	}
	var vars []Variable
	for _, kv := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
		if name, value, ok := strings.Cut(kv, "="); ok {
			vars = append(vars, Variable{Name: name, Value: value, Exported: true})
		}
	}
	o.s.emit(Event{Kind: Variables, Variables: sorted(vars)})
	return nil
}

// completions answers a completion request with what compexport says: whole
// lines, each a JSON string.
func (o *oilsDriver) completions(req int, before string) error {
	out, err := o.query("__rc_complete " + o.quote(before))
	if err != nil {
		return err
	}
	_, cur, _ := splitWords(before)
	o.s.emit(Event{Kind: Completions, Req: req, Word: cur.raw, Items: oilsCompletions(cur, before, out)})
	return nil
}

// oilsCompletions makes Completions of w, the last word of the line before,
// of compexport's output.
func oilsCompletions(w word, before, out string) []Completion {
	kept := strings.TrimSuffix(before, w.raw)
	var items []Completion
	for _, l := range strings.Split(out, "\n") {
		var line string
		if json.Unmarshal([]byte(l), &line) != nil {
			continue // a completion function's own output
		}
		insert, ok := strings.CutPrefix(line, kept)
		if !ok || strings.TrimSpace(insert) == "" {
			continue
		}
		c := Completion{Insert: strings.TrimSuffix(insert, " ")}
		c.NoSpace = c.Insert == insert
		_, whole, _ := splitWords(c.Insert)
		c.Label = whole.value
		if strings.Contains(w.raw, "/") {
			c.Label = baseName(whole.value)
		}
		items = append(items, c)
	}
	slices.SortFunc(items, func(a, b Completion) int { return strings.Compare(a.Label, b.Label) })
	items = slices.Compact(items)
	return items[:min(len(items), maxItems)]
}

// Evaluating code.

// evaluation is a command being evaluated, and what's asked of the shell
// after it: __rc_state, which waits for a line from gate.
type evaluation struct {
	gate, out *os.File // the shell's ends
	asked     int      // how many times
}

// ask evaluates a command, if there is one, and then the shell's state.
//
// An osh that gets SIGINT while it waits to read its socket exits. So it's
// kept from waiting there while that may happen, with something always sent
// that it hasn't read: first it waits at a gate until the command and the
// question after it are sent; that question waits too, until interrupts are
// over; and each interrupt, which may end what waits, first asks again.
func (o *oilsDriver) ask(command string) error {
	gateR, gateW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer gateR.Close()
	defer gateW.Close()
	pass := func(n int) { io.WriteString(gateW, strings.Repeat("\n", n)) }
	out, err := capture(func(out *os.File) error {
		code, err := o.source(command)
		if err != nil {
			return err
		}
		e := &evaluation{gate: gateR, out: out}
		if err := errors.Join(
			o.sendCode("__rc_wait", gateR, o.null, o.null),
			o.sendCode(code, o.with.tty, o.with.tty, o.with.stderr),
			o.askState(e),
		); err != nil {
			return err
		}
		pass(1)
		if err := o.reply(); err != nil {
			return err
		}
		o.interruptible(e)
		err = o.reply() // to the command
		o.interruptible(nil)
		pass(e.asked)
		for i := 0; i < e.asked && err == nil; i++ {
			err = o.reply()
		}
		return err
	})
	if err != nil {
		return err
	}
	// The last that wasn't interrupted.
	fields := strings.Split(out, "\x00")
	end := len(fields) - 1
	for end >= 0 && fields[end] != "__rc_end" {
		end--
	}
	n := 3 + len(o.with.vars)
	if end < n {
		return errors.New("the shell didn't say its state")
	}
	fields = fields[end-n : end]
	o.state = oilsState{status: fields[0], pwd: fields[1], histfile: fields[2], vars: fields[3:]}
	return nil
}

// interruptible: e can be interrupted from here on, or with nil, nothing can.
func (o *oilsDriver) interruptible(e *evaluation) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.running = e
	if e != nil && o.early {
		o.interruptRunning()
	}
	o.early = false
}

func (o *oilsDriver) askState(e *evaluation) error {
	e.asked++
	code := "__rc_state"
	for _, v := range o.with.vars {
		if o.kind == "ysh" {
			code += fmt.Sprintf(" $[get(ENV, '%s', '')]", v)
		} else {
			code += fmt.Sprintf(` "${%s-}"`, v)
		}
	}
	return o.sendCode(code, e.gate, e.out, o.null)
}

// interrupt sends SIGINT to the running command: once it has been sent, if
// it hasn't, and not at all once it's done.
func (o *oilsDriver) interrupt() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.running == nil {
		o.early = true
		return nil
	}
	return o.interruptRunning()
}

func (o *oilsDriver) interruptRunning() error {
	if err := o.askState(o.running); err != nil {
		return err
	}
	return o.baseDriver.interrupt()
}

// source is code that runs a command: itself, or if it's too long to send, a
// file of it. (The shell takes a message in one read, and aborts if that
// isn't all of it, as when it's more than a socket's buffer.)
func (o *oilsDriver) source(command string) (string, error) {
	const longest = 4096
	if len(command) <= longest {
		return command, nil
	}
	file, err := o.with.writeFile("command", command)
	return "source " + o.quote(file), err
}

// quote quotes text for the shell: in ysh, as a J8 string.
func (o *oilsDriver) quote(text string) string {
	if o.kind == "osh" {
		return ansiCQuote(text)
	}
	var b strings.Builder
	b.WriteString("b'")
	for _, c := range []byte(text) {
		switch {
		case c == '\'' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < ' ' || c >= 0x7f:
			fmt.Fprintf(&b, `\y%02x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteString("'")
	return b.String()
}

// query evaluates code for its output alone.
func (o *oilsDriver) query(code string) (string, error) {
	return capture(func(out *os.File) error { return o.eval(code, o.null, out, o.null) })
}

// capture is what's written to the pipe that write is given.
func capture(write func(out *os.File) error) (string, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer r.Close()
	read := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		read <- string(b)
	}()
	err = write(w)
	w.Close()
	return <-read, err
}

// eval evaluates code and waits until it's done.
func (o *oilsDriver) eval(code string, stdin, stdout, stderr *os.File) error {
	if err := o.sendCode(code, stdin, stdout, stderr); err != nil {
		return err
	}
	return o.reply()
}

// sendCode sends code to evaluate: a netstring, with the descriptors sent
// along with its payload.
func (o *oilsDriver) sendCode(code string, stdin, stdout, stderr *os.File) error {
	payload := "EVAL " + code
	if _, err := fmt.Fprintf(o.conn, "%d:", len(payload)); err != nil {
		return err
	}
	fds := unix.UnixRights(int(stdin.Fd()), int(stdout.Fd()), int(stderr.Fd()))
	if _, _, err := o.conn.WriteMsgUnix([]byte(payload), fds, nil); err != nil {
		return err
	}
	_, err := io.WriteString(o.conn, ",")
	return err
}

// reply waits for the reply to the first code sent that has none yet: a
// netstring, "OK " (which says nothing of its status) or an error in the
// protocol, after which the shell exits.
func (o *oilsDriver) reply() error {
	size, err := o.in.ReadString(':')
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(strings.TrimSuffix(size, ":"))
	if err != nil {
		return err
	}
	reply := make([]byte, n+1) // and the comma
	if _, err := io.ReadFull(o.in, reply); err != nil {
		return err
	}
	if !strings.HasPrefix(string(reply), "OK") {
		return fmt.Errorf("fanos: %s", reply[:n])
	}
	return nil
}

// Requests, to serve.

// send writes a request: a count, and its fields.
func (o *oilsDriver) send(fields ...string) error {
	request := append([]string{strconv.Itoa(len(fields))}, fields...)
	_, err := io.WriteString(o.s.req, strings.Join(request, "\x00")+"\x00")
	return err
}

// run asks for a command to run. s.mu is held.
func (o *oilsDriver) run(id int, command string) error {
	o.mu.Lock()
	o.early = false
	o.mu.Unlock()
	return o.send("run", strconv.Itoa(id), command)
}

func (o *oilsDriver) complete(req int, before string) error {
	return o.s.request("complete", strconv.Itoa(req), before)
}
