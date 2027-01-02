package conhost

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// A Host serves a console, which is a terminal: what's read from it is what programs
// write, and what's written to it they have as a terminal sends keys.
type Host struct {
	*driver
	window *window
	hangup func() // once

	mu       sync.Mutex // guards the rest
	more     *sync.Cond // there's output, or a program has gone
	programs []*program // first to last
	objects  map[uintptr]object
	last     uintptr // that we named a program or an object
	screen   screen
	half     rune       // see narrow
	other    uintptr    // the object that's shown in place of the first screen, or 0
	held     []*message // writes, until there's room
	ended    bool       // there's no more output
	input    input
	reads    []*message // that wait for it
	inMode   uint32
	outMode  uint32
	cp       [2]codePage // for input, and output
	title    []uint16
}

// A program is a process in the console.
type program struct {
	name       uintptr // ours
	pid, group uint32
}

// An object is what a program has a handle of.
type object struct {
	input bool
	other bool // a screen that a program made
}

// The modes that a console has at first, but for a terminal's sequences in its output.
const (
	firstInMode  = 0x1f7
	firstOutMode = windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_WRAP_AT_EOL_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
)

// maxUnread is how much output there may be that's not been read, before those who write
// wait.
const maxUnread = 64 * 1024

// Open makes one.
func Open(cols, rows uint16) (*Host, error) {
	d, err := newDriver()
	if err != nil {
		return nil, err
	}
	h := &Host{driver: d, window: newWindow(), screen: newScreen(cols, rows), objects: map[uintptr]object{},
		inMode: firstInMode, outMode: firstOutMode, cp: [2]codePage{utf8Page, utf8Page}}
	h.more = sync.NewCond(&h.mu)
	h.hangup = sync.OnceFunc(func() { go h.endAll() })
	go h.serve()
	return h, nil
}

var setConsoleCtrlHandler = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler")

// serve answers programs until there can be none.
func (h *Host) serve() {
	for {
		m, err := h.next()
		if err != nil {
			break
		}
		h.mu.Lock()
		h.serving = m
		h.handle(m)
		h.serving = nil
		h.mu.Unlock()
	}
	h.end()
	h.window.close()
	h.close()
}

// end ends the output.
func (h *Host) end() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ended = true
	h.release()
	h.more.Broadcast()
}

// release has those go on who wait to write.
func (h *Host) release() {
	for _, m := range h.held {
		h.wrote(m)
	}
	h.held = nil
}

// Read reads what programs write.
func (h *Host) Read(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for len(h.screen.out) == 0 {
		if h.ended {
			return 0, os.ErrClosed
		}
		h.more.Wait()
	}
	n := copy(p, h.screen.out)
	h.screen.out = append(h.screen.out[:0], h.screen.out[n:]...)
	if len(h.screen.out) < maxUnread {
		h.release()
	}
	return n, nil
}

// Resize sets its size, which programs that ask to are told of.
func (h *Host) Resize(cols, rows uint16) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.screen.Resize(cols, rows)
	if h.inMode&windows.ENABLE_WINDOW_INPUT != 0 {
		h.add(resized(cols, rows))
	}
	return nil
}

// Write types, as a terminal sends keys.
func (h *Host) Write(p []byte) (int, error) {
	for rest := p; len(rest) > 0; {
		n := slices.Index(rest, 3) // ^C
		if n < 0 {
			n = len(rest)
		}
		h.mu.Lock()
		sequences := h.inMode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0
		signals := h.inMode&windows.ENABLE_PROCESSED_INPUT != 0
		if !signals && n < len(rest) {
			n++
		}
		h.add(layout(keyFor).keys(string(rest[:n]), sequences)...)
		h.mu.Unlock()
		rest = rest[n:]
		if signals && len(rest) > 0 {
			h.signal(windows.CTRL_C_EVENT, 0)
			rest = rest[1:]
		}
	}
	return len(p), nil
}

// Expect has a program's own echo of lines that are about to be typed left out of the
// output.
func (h *Host) Expect(text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.screen.Expect(text)
}

// Unread takes what's typed, and not read.
func (h *Host) Unread() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.screen.Forget()
	defer h.add()
	return h.input.clear()
}

// add adds to the input, and has those read it who wait to.
func (h *Host) add(events ...event) {
	h.input.events = append(h.input.events, events...)
	h.reads = slices.DeleteFunc(h.reads, h.give)
	if len(h.input.events) > 0 {
		windows.SetEvent(h.typed)
	} else {
		windows.ResetEvent(h.typed)
	}
}

// give answers a read, if it can.
func (h *Host) give(m *message) bool {
	if m.call() == getConsoleInput {
		if len(h.input.events) == 0 {
			return false
		}
		h.giveEvents(m)
		return true
	}
	isWide := m.call() == readConsole && argsAs[readConsoleArgs](m).wide != 0
	encode := h.cp[0].encode
	if isWide {
		encode = wide
	}
	out, ok := h.input.take(m.room(), h.inMode&windows.ENABLE_LINE_INPUT != 0, isWide, encode)
	if !ok {
		return false
	}
	// ^Z at the start of a line is the end, to ReadFile.
	if (m.function == rawRead || argsAs[readConsoleArgs](m).endsByZ != 0) && h.inMode&windows.ENABLE_PROCESSED_INPUT != 0 && len(out) > 0 && out[0] == 0x1a {
		out, h.input.rest = nil, nil
	}
	h.hasRead(m, success, out)
	return true
}

func (h *Host) hasRead(m *message, status uintptr, out []byte) {
	if m.call() == readConsole {
		argsAs[readConsoleArgs](m).n = uint32(len(out))
	}
	h.answer(m, status, out)
}

// giveEvents gives those there are.
func (h *Host) giveEvents(m *message) {
	args, events := argsAs[getConsoleInputArgs](m), h.input.events
	events = events[:min(len(events), m.room()/len(event{}))]
	var out []byte
	for _, e := range events {
		out = append(out, e[:]...)
	}
	args.n = uint32(len(events))
	if args.flags&peek == 0 {
		h.input.events = slices.Delete(h.input.events, 0, len(events))
	}
	h.answer(m, success, out)
}

// signal has Windows tell the programs of a group of an event, or for 0, all of them.
func (h *Host) signal(event, group uint32) {
	h.mu.Lock()
	if event == windows.CTRL_C_EVENT || event == windows.CTRL_BREAK_EVENT {
		h.reads = slices.DeleteFunc(h.reads, func(m *message) bool {
			line := m.call() != getConsoleInput
			if line {
				h.hasRead(m, alerted, nil)
			}
			return line
		})
	}
	programs := slices.Clone(h.programs)
	h.mu.Unlock()
	if strings.Contains(os.Getenv("TRY"), "oldest") {
		slices.Reverse(programs)
	}
	for _, p := range slices.Backward(programs) {
		if group == 0 || p.group == group {
			h.window.tell(p.pid, event)
		}
	}
}

// Hangup ends all that runs in it, as closing a console's window does, and then its
// output: soon, whether they have or not.
func (h *Host) Hangup() { h.hangup() }

func (h *Host) Close() error {
	h.Hangup()
	h.end()
	return nil
}

func (h *Host) endAll() {
	windows.CloseHandle(h.reference)
	h.signal(windows.CTRL_CLOSE_EVENT, 0)
	late := time.AfterFunc(time.Second, h.end)
	defer late.Stop()
	h.mu.Lock()
	for len(h.programs) > 0 && !h.ended {
		h.more.Wait()
	}
	h.mu.Unlock()
	h.end()
}

// Mode is for its input, as its programs have it: windows.ENABLE_ECHO_INPUT, and others.
func (h *Host) Mode() uint32 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.inMode
}

// Programs are those in it, first to last, that the driver knows of: some may have gone, and h not have been
// told yet, which it is once it has answered what's asked after that.
func (h *Host) Programs() []int {
	if end, err := h.open(outputName); err == nil {
		windows.CloseHandle(end)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var pids []int
	for _, p := range h.programs {
		pids = append(pids, int(p.pid))
	}
	return pids
}

// Reading reports whether any of them waits for a line, or for text.
func (h *Host) Reading() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.ContainsFunc(h.reads, func(m *message) bool { return m.call() != getConsoleInput })
}

// Reset puts back its first modes, and drops what was typed.
func (h *Host) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inMode, h.outMode = firstInMode, firstOutMode
	h.screen.attributes = plain
	h.show(0)
	h.input.clear()
	h.add()
}

// Start starts a program in it. The console is its stdin, stdout and stderr, but for any
// that cmd has as a file.
func (h *Host) Start(cmd *exec.Cmd) (*os.Process, error) {
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	var std [3]windows.Handle
	for i, in := range []any{cmd.Stdin, cmd.Stdout, cmd.Stderr} {
		if f, _ := in.(*os.File); f != nil {
			std[i] = windows.Handle(f.Fd())
			continue
		}
		end, err := h.open([]string{inputName, outputName, outputName}[i])
		if err != nil {
			return nil, err
		}
		defer windows.CloseHandle(end)
		std[i] = end
	}
	// It inherits whether ^C is ignored, as it may be here.
	setConsoleCtrlHandler.Call(0, 0)
	return startIn(h.reference, cmd, std)
}
