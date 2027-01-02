package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What's here is from microsoft/terminal, which is under the MIT license:
// dep/Console/condrv.h and conmsgl1.h to conmsgl3.h, and src/server.

// A descriptor begins each message from the driver.
type descriptor struct {
	id                           windows.LUID
	process, object              uintptr // as we named them
	function, input, output, pad uint32
}

// A message is one from the driver, and our answer to it.
type message struct {
	descriptor
	body [256]byte // an object to create, or a call's number, its arguments' size and them
}

func (m *message) call() uint32     { return binary.LittleEndian.Uint32(m.body[0:]) }
func (m *message) argsSize() uint32 { return binary.LittleEndian.Uint32(m.body[4:]) }
func (m *message) args() []byte     { return m.body[8 : 8+min(m.argsSize(), 200)] }

// data is in a call's arguments, and then what it read from or writes to.
type data struct {
	at           unsafe.Pointer
	size, offset uint32
}

type operation struct {
	id windows.LUID
	data
}

type completion struct {
	id          windows.LUID
	status      uintptr
	information uintptr
	data
}

// What a message asks.
const (
	connect = 1 + iota
	disconnect
	createObject
	closeObject
	rawWrite
	rawRead
	userDefined
	rawFlush
)

const (
	ioctlReadIO        = 0x50<<16 | 1<<2 | 2
	ioctlCompleteIO    = 0x50<<16 | 2<<2 | 3
	ioctlReadInput     = 0x50<<16 | 3<<2 | 3
	ioctlWriteOutput   = 0x50<<16 | 4<<2 | 3
	ioctlSetServerInfo = 0x50<<16 | 7<<2 | 3
)

const (
	success      = 0
	alerted      = 0x101
	unsuccessful = 0xC0000001
	badHandle    = 0xC0000008
	notSupported = 0xC00000BB
)

// Calls, by layer and number.
const (
	getCP = 1<<24 + iota
	getMode
	setMode
	getNumberOfInputEvents
	getConsoleInput
	readConsole
	writeConsole
	notifyLastClose
	getLangID
)

const (
	fillOutput = 2<<24 + iota
	generateCtrlEvent
	setActiveScreenBuffer
	flushInput
	setCP
	getCursorInfo
	setCursorInfo
	getScreenBufferInfo
	setScreenBufferInfo
	setScreenBufferSize
	setCursorPosition
	getLargestWindowSize
	scrollScreenBuffer
	setTextAttribute
	setWindowInfo
	readOutputString
	writeInput
	writeOutput
	writeOutputString
	readOutput
	getTitle
	setTitle
)

const (
	getMouseInfo   = 3<<24 + 1
	getCurrentFont = 3<<24 + 4
	getDisplayMode = 3<<24 + 17
	getWindow      = 3<<24 + 31
	getProcessList = 3<<24 + 41
	getHistory     = 3<<24 + 42
)

var names = [3][]string{
	strings.Fields("GetCP GetMode SetMode GetNumberOfInputEvents GetConsoleInput ReadConsole WriteConsole NotifyLastClose GetLangId MapBitmap"),
	strings.Fields("FillOutput GenerateCtrlEvent SetActiveScreenBuffer FlushInput SetCP GetCursorInfo SetCursorInfo GetScreenBufferInfo SetScreenBufferInfo SetScreenBufferSize SetCursorPosition GetLargestWindowSize ScrollScreenBuffer SetTextAttribute SetWindowInfo ReadOutputString WriteInput WriteOutput WriteOutputString ReadOutput GetTitle SetTitle"),
	strings.Fields("GetNumberOfFonts GetMouseInfo GetFontInfo GetFontSize GetCurrentFont SetFont SetIcon InvalidateBitmapRect VDMOperation SetCursor ShowCursor MenuControl SetPalette SetDisplayMode RegisterVDM GetHardwareState SetHardwareState GetDisplayMode AddAlias GetAlias GetAliasesLength GetAliasExesLength GetAliases GetAliasExes ExpungeCommandHistory SetNumberOfCommands GetCommandHistoryLength GetCommandHistory SetKeyShortcuts SetMenuClose GetKeyboardLayoutName GetConsoleWindow CharType SetLocalEUDC SetCursorMode GetCursorMode RegisterOS2 SetOS2OemFormat GetNlsMode SetNlsMode GetSelectionInfo GetConsoleProcessList GetHistory SetHistory SetCurrentFont"),
}

func callName(n uint32) string {
	if layer := int(n>>24) - 1; layer >= 0 && layer < 3 && int(n&0xffffff) < len(names[layer]) {
		return names[layer][n&0xffffff]
	}
	return fmt.Sprintf("call %#x", n)
}

const (
	processedInput = 1
	lineInput      = 2
	echoInput      = 4
)

const cols, rows = 100, 30

// A program is one in the console.
type program struct {
	name  string
	pid   uint32
	group uint32
}

// A host is the console's side of the driver.
type host struct {
	server, reference, ready windows.Handle
	log                      io.Writer
	start                    time.Time
	waiting                  chan string // told of each read that waits
	window                   uintptr
	quiet                    bool // not to tell Windows of each program

	mu       sync.Mutex
	programs map[uintptr]*program
	objects  map[uintptr]string
	opening  string // what we're to call the next object
	last     uintptr
	input    [][20]byte // the keys typed that aren't read, as INPUT_RECORDs
	line     []uint16   // the rest of a line that's been read in part
	reads    []*message
	inMode   uint32
	outMode  uint32
	cp       [2]uint32 // for input, and output
	x, y     int16
	title    []byte
	said     string // what the last request was, and how often
	times    int
	counts   map[string]int
	wrote    int // bytes
}

func newHost(log io.Writer) (*host, error) {
	h := &host{log: log, start: time.Now(), waiting: make(chan string, 100), programs: map[uintptr]*program{},
		objects: map[uintptr]string{}, last: 100, inMode: 0x1f7, outMode: 3, cp: [2]uint32{437, 437}, counts: map[string]int{}}
	var err error
	if h.server, err = open(`\Device\ConDrv\Server`, 0, windows.GENERIC_ALL, false, 0); err != nil {
		return nil, fmt.Errorf("the driver's server: %w", err)
	}
	if h.reference, err = h.client(`\Reference`, false); err != nil {
		return nil, fmt.Errorf("the reference: %w", err)
	}
	if h.ready, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		return nil, err
	}
	info := new(windows.Handle)
	*info = h.ready
	if err := h.control(ioctlSetServerInfo, unsafe.Pointer(info), 8, nil, 0); err != nil {
		return nil, fmt.Errorf("its event: %w", err)
	}
	made := make(chan uintptr)
	go makeWindow(made)
	h.window = <-made
	go h.serve()
	return h, nil
}

// makeWindow makes a window that's never shown, and answers what it's sent. MSYS2's
// programs take a console without one for none.
func makeWindow(made chan<- uintptr) {
	runtime.LockOSThread()
	user32 := windows.NewLazySystemDLL("user32.dll")
	class, _ := windows.UTF16PtrFromString("STATIC")
	const messageOnly = ^uintptr(2) // HWND_MESSAGE
	window, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
	made <- window
	var msg [64]byte
	for {
		if more, _, _ := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(more) <= 0 {
			return
		}
		user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// open opens one of the driver's objects.
func open(name string, parent windows.Handle, access uint32, inherit bool, options uint32) (windows.Handle, error) {
	path, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	about := &windows.OBJECT_ATTRIBUTES{RootDirectory: parent, ObjectName: path, Attributes: windows.OBJ_CASE_INSENSITIVE}
	about.Length = uint32(unsafe.Sizeof(*about))
	if inherit {
		about.Attributes |= windows.OBJ_INHERIT
	}
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, access, about, &status, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, options, 0, 0)
	return handle, err
}

// client opens an end of ours for a program.
func (h *host) client(name string, inherit bool) (windows.Handle, error) {
	return open(name, h.server, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.SYNCHRONIZE, inherit, windows.FILE_SYNCHRONOUS_IO_NONALERT)
}

// control asks the driver something. Several may at once, so each has its own event.
func (h *host) control(code uint32, in unsafe.Pointer, inSize uint32, out unsafe.Pointer, outSize uint32) error {
	done, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(done)
	overlapped := &windows.Overlapped{HEvent: done}
	var n uint32
	err = windows.DeviceIoControl(h.server, code, (*byte)(in), inSize, (*byte)(out), outSize, nil, overlapped)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		err = windows.GetOverlappedResult(h.server, overlapped, &n, true)
	}
	runtime.KeepAlive(overlapped)
	return err
}

// serve answers requests until there can be no more.
func (h *host) serve() {
	for {
		m := new(message)
		if err := h.control(ioctlReadIO, nil, 0, unsafe.Pointer(m), uint32(unsafe.Sizeof(*m))); err != nil {
			h.mu.Lock()
			h.printf("-- no more requests: %v", err)
			h.mu.Unlock()
			close(h.waiting)
			return
		}
		h.mu.Lock()
		h.handle(m)
		h.mu.Unlock()
	}
}

// printf logs something, or counts it if it's as the last was.
func (h *host) printf(format string, args ...any) {
	if h.log == nil {
		return
	}
	said := fmt.Sprintf(format, args...)
	if said == h.said {
		h.times++
		return
	}
	if h.times > 0 {
		fmt.Fprintf(h.log, "%8s ... %d more times\n", "", h.times)
	}
	h.said, h.times = said, 0
	fmt.Fprintf(h.log, "%8.3f %s\n", time.Since(h.start).Seconds(), said)
}

// read gets what a request came with, past its arguments.
func (h *host) read(m *message, offset, size uint32) []byte {
	if size == 0 {
		return nil
	}
	buf := make([]byte, size)
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&buf[0])
	op := &operation{m.id, data{unsafe.Pointer(&buf[0]), size, offset}}
	if err := h.control(ioctlReadInput, unsafe.Pointer(op), uint32(unsafe.Sizeof(*op)), nil, 0); err != nil {
		h.printf("-- reading its input: %v", err)
	}
	return buf
}

// answer ends a request. out is what's written to where it reads to, if anything.
func (h *host) answer(m *message, status uintptr, out []byte) {
	h.finish(m, status, uintptr(len(out)), out)
}

func (h *host) finish(m *message, status, information uintptr, out []byte) {
	var pin runtime.Pinner
	defer pin.Unpin()
	var offset uint32
	c := &completion{id: m.id, status: status, information: information}
	if m.function == userDefined {
		offset = m.argsSize()
		if offset > 0 {
			pin.Pin(m)
			c.data = data{unsafe.Pointer(&m.body[8]), offset, 0}
		}
	}
	if len(out) > 0 {
		pin.Pin(&out[0])
		if m.function == connect {
			c.data = data{unsafe.Pointer(&out[0]), uint32(len(out)), 0}
		} else {
			op := &operation{m.id, data{unsafe.Pointer(&out[0]), uint32(len(out)), offset}}
			if err := h.control(ioctlWriteOutput, unsafe.Pointer(op), uint32(unsafe.Sizeof(*op)), nil, 0); err != nil {
				h.printf("-- writing its output: %v", err)
			}
		}
	}
	if err := h.control(ioctlCompleteIO, unsafe.Pointer(c), uint32(unsafe.Sizeof(*c)), nil, 0); err != nil {
		h.printf("-- answering: %v", err)
	}
}

func (h *host) add(object string) uintptr {
	h.last++
	h.objects[h.last] = object
	return h.last
}

func (h *host) who(m *message) string {
	if p := h.programs[m.process]; p != nil {
		return fmt.Sprintf("%s(%d)", p.name, p.pid)
	}
	return fmt.Sprintf("?%d", m.process)
}

func (h *host) what(m *message) string {
	if name, ok := h.objects[m.object]; ok {
		return name
	}
	return fmt.Sprintf("?%d", m.object)
}

// handle answers one request, or leaves it to wait.
func (h *host) handle(m *message) {
	switch m.function {
	case connect:
		about := h.read(m, 0, 1340)
		le := binary.LittleEndian
		p := &program{name: wide(about[560 : 560+min(int(le.Uint16(about[558:])), 254)]), pid: uint32(m.process), group: le.Uint32(about[28:])}
		if p.name == "" {
			p.name = exeOf(p.pid)
		}
		h.last++
		id := h.last
		h.programs[id] = p
		if len(h.title) == 0 {
			h.title = about[36 : 36+min(int(le.Uint16(about[34:])), 520)]
		}
		if about[32] != 0 && !h.quiet {
			h.announce(p.pid, uint32(m.object))
		}
		in, out := h.add("own in"), h.add("own out")
		h.printf("%s connects, thread %d, group %d, console program %v", h.whoID(id), m.object, p.group, about[32] != 0)
		reply := make([]byte, 24)
		le.PutUint64(reply[0:], uint64(id))
		le.PutUint64(reply[8:], uint64(in))
		le.PutUint64(reply[16:], uint64(out))
		h.answer(m, success, reply)
	case disconnect:
		h.printf("%s disconnects", h.who(m))
		h.reads = slices.DeleteFunc(h.reads, func(r *message) bool { return r.process == m.process })
		delete(h.programs, m.process)
		h.answer(m, success, nil)
	case createObject:
		kind, access := m.call(), binary.LittleEndian.Uint32(m.body[8:])
		name := h.opening
		if name == "" {
			name = map[uint32]string{1: "CONIN$", 2: "CONOUT$", 3: "new screen", 4: "CON"}[kind]
			if kind == 4 && access&(windows.GENERIC_READ|windows.GENERIC_WRITE) == windows.GENERIC_READ {
				name = "CONIN$"
			}
		}
		h.printf("%s opens %s (kind %d, access %#x)", h.who(m), name, kind, access)
		h.finish(m, success, h.add(name), nil)
	case closeObject:
		h.printf("%s closes %s", h.who(m), h.what(m))
		delete(h.objects, m.object)
		h.answer(m, success, nil)
	case rawWrite:
		h.write(m, h.read(m, 0, m.input), false, "WriteFile")
	case rawRead:
		h.wait(m, "ReadFile")
	case rawFlush:
		h.printf("%s flushes %s", h.who(m), h.what(m))
		h.flush()
		h.answer(m, success, nil)
	case userDefined:
		name := callName(m.call())
		h.counts[name]++
		h.serveCall(m, name)
	default:
		h.printf("%s asks %d", h.who(m), m.function)
		h.answer(m, unsuccessful, nil)
	}
}

func (h *host) whoID(id uintptr) string { return h.who(&message{descriptor: descriptor{process: id}}) }

// write is a program's output.
func (h *host) write(m *message, text []byte, isWide bool, how string) {
	h.wrote += len(text)
	said := string(text)
	if isWide {
		said = wide(text)
	}
	for _, c := range said {
		switch {
		case c == '\r':
			h.x = 0
		case c == '\n':
			h.x, h.y = 0, min(h.y+1, 8999)
		case c == '\b':
			h.x = max(h.x-1, 0)
		case c >= ' ':
			if h.x++; h.x == cols {
				h.x, h.y = 0, h.y+1
			}
		}
	}
	h.printf("%s %s to %s: %q", h.who(m), how, h.what(m), said)
	if m.function == userDefined {
		binary.LittleEndian.PutUint32(m.args(), uint32(len(text)))
	}
	h.finish(m, success, uintptr(len(text)), nil)
}

// serveCall answers a call of the console's own.
func (h *host) serveCall(m *message, name string) {
	le, args := binary.LittleEndian, m.args()
	rest := 8 + m.argsSize()
	input := strings.Contains(h.what(m), "in") || strings.Contains(h.what(m), "IN")
	note := func(format string, a ...any) {
		h.printf("%s %s %s %s", h.who(m), name, h.what(m), fmt.Sprintf(format, a...))
	}
	switch m.call() {
	case getNumberOfInputEvents, getConsoleInput, readConsole, flushInput, writeInput:
		if !input {
			note("isn't input")
			h.answer(m, badHandle, nil)
			return
		}
	case writeConsole, getScreenBufferInfo, setScreenBufferInfo, setScreenBufferSize, getCursorInfo, setCursorInfo, setCursorPosition, getCurrentFont,
		getLargestWindowSize, scrollScreenBuffer, setTextAttribute, setWindowInfo, readOutput, readOutputString, writeOutput, writeOutputString, fillOutput, setActiveScreenBuffer:
		if input {
			note("isn't output")
			h.answer(m, badHandle, nil)
			return
		}
	}
	switch m.call() {
	case writeConsole:
		h.write(m, h.read(m, rest, m.input-rest), args[4] != 0, map[bool]string{true: "WriteConsoleW", false: "WriteConsoleA"}[args[4] != 0])
		return
	case readConsole:
		how := "ReadConsoleA"
		if args[0] != 0 {
			how = "ReadConsoleW"
		}
		h.wait(m, fmt.Sprintf("%s (initial %d, wakes on %#x)", how, le.Uint32(args[4:]), le.Uint32(args[8:])))
		return
	case getConsoleInput:
		flags := le.Uint16(args[4:])
		if flags&2 == 0 {
			h.wait(m, fmt.Sprintf("ReadConsoleInput (flags %d)", flags))
			return
		}
		note("flags %d, %d there", flags, len(h.input))
		h.giveKeys(m)
		return
	case getMode:
		mode := h.outMode
		if input {
			mode = h.inMode
		}
		le.PutUint32(args, mode)
		note("%#x", mode)
	case setMode:
		if input {
			h.inMode = le.Uint32(args)
		} else {
			h.outMode = le.Uint32(args)
		}
		note("%#x", le.Uint32(args))
	case getCP:
		le.PutUint32(args, h.cp[min(args[4], 1)])
		note("%d", le.Uint32(args))
	case setCP:
		h.cp[min(args[4], 1)] = le.Uint32(args)
		note("%d", le.Uint32(args))
	case getNumberOfInputEvents:
		le.PutUint32(args, uint32(len(h.input)))
		note("%d", len(h.input))
	case flushInput:
		note("")
		h.flush()
	case writeInput:
		keys := h.read(m, rest, m.input-rest)
		var put [][20]byte
		for ; len(keys) >= 20; keys = keys[20:] {
			put = append(put, [20]byte(keys))
		}
		note("%d, after what's there: %v", len(put), args[5] != 0)
		le.PutUint32(args, uint32(len(put)))
		h.answer(m, success, nil)
		if args[5] != 0 {
			put = append(h.input, put...)
		}
		h.input = put
		if len(h.input) > 0 {
			windows.SetEvent(h.ready)
		} else {
			windows.ResetEvent(h.ready)
		}
		h.give()
		return
	case getLangID:
		note("")
		h.answer(m, notSupported, nil)
		return
	case generateCtrlEvent:
		note("event %d, group %d", le.Uint32(args), le.Uint32(args[4:]))
		go h.signal(le.Uint32(args), le.Uint32(args[4:]))
	case getCursorInfo:
		le.PutUint32(args, 25)
		args[4] = 1
		note("")
	case getScreenBufferInfo:
		clear(args)
		coord := func(at int, x, y int16) {
			le.PutUint16(args[at:], uint16(x))
			le.PutUint16(args[at+2:], uint16(y))
		}
		top := max(h.y-rows+1, 0)
		coord(0, cols, 9001)
		coord(4, h.x, h.y)
		coord(8, 0, top)
		le.PutUint16(args[12:], 7)
		coord(14, cols-1, rows-1)
		coord(18, cols, rows)
		le.PutUint16(args[22:], 0xf5)
		note("cursor %d,%d", h.x, h.y)
	case setCursorPosition:
		h.x, h.y = int16(le.Uint16(args)), int16(le.Uint16(args[2:]))
		note("%d,%d", h.x, h.y)
	case getLargestWindowSize:
		le.PutUint16(args, cols)
		le.PutUint16(args[2:], rows)
		note("")
	case getTitle:
		n := min(len(h.title), int(m.output)-int(m.argsSize()))
		le.PutUint32(args, uint32(len(h.title)/2))
		note("")
		h.answer(m, success, h.title[:max(n, 0)&^1])
		return
	case setTitle:
		h.title = h.read(m, rest, m.input-rest)
		note("%q", wide(h.title))
	case writeOutputString:
		text := h.read(m, rest, m.input-rest)
		kind := le.Uint32(args[4:])
		note("at %d,%d kind %d: %q", int16(le.Uint16(args)), int16(le.Uint16(args[2:])), kind, wide(text))
		le.PutUint32(args[8:], uint32(len(text)/map[bool]int{true: 1, false: 2}[kind == 1]))
	case writeOutput:
		note("to %v", region(args))
		h.read(m, rest, m.input-rest)
	case readOutput, readOutputString:
		note("%v", region(args))
		h.answer(m, success, make([]byte, m.output-m.argsSize()))
		return
	case getProcessList:
		var list []byte
		for _, p := range h.programs {
			list = le.AppendUint32(list, p.pid)
		}
		le.PutUint32(args, uint32(len(h.programs)))
		note("%d", len(h.programs))
		if len(list) > int(m.output-m.argsSize()) {
			list = nil
		}
		h.answer(m, success, list)
		return
	case getWindow:
		le.PutUint64(args, uint64(h.window))
		note("")
	case getDisplayMode, getMouseInfo:
		clear(args)
		note("none")
	case setCursorInfo, setTextAttribute, setWindowInfo, setScreenBufferInfo, setScreenBufferSize, scrollScreenBuffer, setActiveScreenBuffer, fillOutput:
		note("% x", args[:min(len(args), 24)])
	default:
		note("not answered")
		h.answer(m, notSupported, nil)
		return
	}
	h.answer(m, success, nil)
}

// wait has a read wait for what's typed, if that isn't there.
func (h *host) wait(m *message, how string) {
	said := fmt.Sprintf("%s %s from %s, mode %#x", h.who(m), how, h.what(m), h.inMode)
	h.printf("%s", said)
	h.reads = append(h.reads, m)
	h.give()
	if slices.Contains(h.reads, m) {
		select {
		case h.waiting <- said:
		default:
		}
	}
}

func (h *host) flush() {
	h.input, h.line = nil, nil
	windows.ResetEvent(h.ready)
}

// typeKeys types text, as keys.
func (h *host) typeKeys(text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.printf("== typed: %q", text)
	for _, c := range utf16.Encode([]rune(text)) {
		for _, down := range []uint32{1, 0} {
			var r [20]byte
			le := binary.LittleEndian
			le.PutUint16(r[0:], 1)
			le.PutUint32(r[4:], down)
			le.PutUint16(r[8:], 1)
			key, _, _ := procVkKeyScan.Call(uintptr(c))
			le.PutUint16(r[10:], uint16(key&0xff))
			le.PutUint16(r[14:], c)
			if key>>8&1 != 0 {
				le.PutUint32(r[16:], 0x10) // Shift
			}
			if c == 3 {
				le.PutUint32(r[16:], 0x08) // Ctrl
			}
			h.input = append(h.input, r)
		}
	}
	windows.SetEvent(h.ready)
	h.give()
}

var procVkKeyScan = windows.NewLazySystemDLL("user32.dll").NewProc("VkKeyScanW")

// give answers the reads that it can.
func (h *host) give() {
	for len(h.reads) > 0 {
		m := h.reads[0]
		if m.function == userDefined && m.call() == getConsoleInput {
			if len(h.input) == 0 {
				return
			}
			h.reads = h.reads[1:]
			h.giveKeys(m)
			continue
		}
		if len(h.line) == 0 && !h.takeLine() {
			return
		}
		h.reads = h.reads[1:]
		isWide := m.function == userDefined && m.args()[0] != 0
		room, unit := int(m.output), 1
		if m.function == userDefined {
			room -= int(m.argsSize())
		}
		if isWide {
			unit = 2
		}
		n := min(room/unit, len(h.line))
		var out []byte
		for _, c := range h.line[:n] {
			if isWide {
				out = binary.LittleEndian.AppendUint16(out, c)
			} else {
				out = append(out, byte(c))
			}
		}
		h.line = h.line[n:]
		if m.function == userDefined {
			binary.LittleEndian.PutUint32(m.args()[16:], uint32(len(out)))
		}
		h.printf("%s has read %q", h.who(m), out)
		h.answer(m, success, out)
	}
}

// takeLine takes a line of the keys typed, or without line input, any.
func (h *host) takeLine() bool {
	lines := h.inMode&lineInput != 0
	var line []uint16
	for i, r := range h.input {
		c := binary.LittleEndian.Uint16(r[14:])
		if r[4] == 0 || c == 0 {
			continue
		}
		line = append(line, c)
		if lines && c == '\r' {
			h.line, h.input = append(line, '\n'), h.input[i+1:]
			break
		}
	}
	if !lines && len(line) > 0 {
		h.line, h.input = line, nil
	}
	if len(h.input) == 0 {
		windows.ResetEvent(h.ready)
	}
	return len(h.line) > 0
}

// giveKeys gives keys as they are.
func (h *host) giveKeys(m *message) {
	args := m.args()
	n := min(int(m.output-m.argsSize())/20, len(h.input))
	var out []byte
	for _, r := range h.input[:n] {
		out = append(out, r[:]...)
	}
	binary.LittleEndian.PutUint32(args, uint32(n))
	if args[4]&1 == 0 {
		h.input = h.input[n:]
		if len(h.input) == 0 {
			windows.ResetEvent(h.ready)
		}
	}
	h.answer(m, success, out)
}

// announce tells Windows of a program that's in our console, as conhost does.
func (h *host) announce(pid, thread uint32) {
	about := &struct{ pid, flags uint32 }{pid, 1}
	status, _, _ := procConsoleControl.Call(1, uintptr(unsafe.Pointer(about)), unsafe.Sizeof(*about))
	if status != 0 {
		h.printf("== announcing %d: %#x", pid, uint32(status))
	}
	if len(h.programs) == 1 { // the window counts as the first one's
		owner := &struct {
			window      uintptr
			pid, thread uint32
		}{h.window, pid, thread}
		status, _, _ := procConsoleControl.Call(6, uintptr(unsafe.Pointer(owner)), unsafe.Sizeof(*owner))
		h.printf("== the window's owner is %d: %#x", pid, uint32(status))
	}
}

// signal has Windows tell the programs of a group of an event (^C is 0), or all of
// them for group 0. Theirs is a call of user32's that isn't documented.
func (h *host) signal(event, group uint32) {
	h.mu.Lock()
	for _, m := range h.reads {
		if m.function == rawRead || m.call() == readConsole {
			h.printf("%s's read ends", h.who(m))
			if m.function == userDefined {
				binary.LittleEndian.PutUint32(m.args()[16:], 0)
			}
			h.answer(m, alerted, nil)
		}
	}
	h.reads = slices.DeleteFunc(h.reads, func(m *message) bool { return m.function == rawRead || m.call() == readConsole })
	programs := slices.Collect(maps.Values(h.programs))
	h.mu.Unlock()
	for _, p := range programs {
		if group != 0 && p.group != group {
			continue
		}
		task := &struct {
			pid, window  uintptr
			event, flags uint32
		}{pid: uintptr(p.pid), window: h.window, event: event, flags: 1 << event}
		status, _, _ := procConsoleControl.Call(7, uintptr(unsafe.Pointer(task)), unsafe.Sizeof(*task))
		h.mu.Lock()
		h.printf("== event %d to %s(%d): %#x", event, p.name, p.pid, uint32(status))
		h.mu.Unlock()
	}
}

var procConsoleControl = windows.NewLazySystemDLL("user32.dll").NewProc("ConsoleControl")

func region(b []byte) []int16 {
	var r []int16
	for i := 0; i+1 < min(len(b), 8); i += 2 {
		r = append(r, int16(binary.LittleEndian.Uint16(b[i:])))
	}
	return r
}

// wide is UTF-16's text.
func wide(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}
