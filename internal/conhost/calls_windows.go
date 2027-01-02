package conhost

import (
	"encoding/binary"
	"slices"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// handle answers a program's request, or leaves it to wait.
func (h *host) handle(m *message) {
	switch m.function {
	case connect:
		h.connect(m)
	case disconnect:
		h.programs = slices.DeleteFunc(h.programs, func(p *program) bool { return p.name == m.process })
		gone := func(r *message) bool { return r.process == m.process }
		h.reads, h.held = slices.DeleteFunc(h.reads, gone), slices.DeleteFunc(h.held, gone)
		h.answer(m, success, nil)
		h.more.Broadcast()
	case createObject:
		const ( // kinds
			currentInput = 1 + iota
			currentOutput
			newOutput
			generic // CON, by what it's for
		)
		kind, access := binary.LittleEndian.Uint32(m.body[0:]), binary.LittleEndian.Uint32(m.body[8:])
		reads := access&(windows.GENERIC_READ|windows.GENERIC_WRITE) == windows.GENERIC_READ
		h.complete(m, success, h.name(object{input: kind == currentInput || kind == generic && reads, other: kind == newOutput}), nil)
	case closeObject:
		if m.object == h.other {
			h.show(0)
		}
		delete(h.objects, m.object)
		h.answer(m, success, nil)
	case rawWrite:
		h.write(m, h.cp[1].decode(h.read(m)))
	case rawRead:
		h.wait(m)
	case rawFlush:
		h.input.drop()
		h.add()
		h.answer(m, success, nil)
	case userDefined:
		h.handleCall(m)
	default:
		h.answer(m, unsuccessful, nil)
	}
}

// name names an object.
func (h *host) name(o object) uintptr {
	h.last++
	h.objects[h.last] = o
	return h.last
}

// connect is for a process that has come to be in the console.
func (h *host) connect(m *message) {
	le := binary.LittleEndian
	about := h.readAt(m, 0, 1340) // CONSOLE_SERVER_MSG
	if about == nil {
		h.answer(m, unsuccessful, nil)
		return
	}
	h.last++
	p := &program{name: h.last, pid: uint32(m.process), group: le.Uint32(about[28:])}
	h.programs = append(h.programs, p)
	if consoleApp := about[32] != 0; consoleApp {
		h.window.announce(p.pid, uint32(m.object), len(h.programs) == 1)
	}
	var names []byte
	for _, name := range []uintptr{p.name, h.name(object{input: true}), h.name(object{})} {
		names = le.AppendUint64(names, uint64(name))
	}
	h.answer(m, success, names)
}

// write writes a program's output.
func (h *host) write(m *message, text []byte) {
	trace("write %q", text)
	if o := h.objects[m.object]; !o.other || h.other == m.object {
		const keepsColumn = windows.DISABLE_NEWLINE_AUTO_RETURN
		h.screen.write(text, h.outMode&keepsColumn == 0)
		h.more.Broadcast()
	}
	if len(h.screen.out) > maxUnread && !h.ended {
		h.held = append(h.held, m)
		return
	}
	h.wrote(m)
}

// wrote answers one who wrote.
func (h *host) wrote(m *message) {
	n := m.input
	if m.function == userDefined {
		n -= 8 + uint32(len(m.args()))
		binary.LittleEndian.PutUint32(m.args(), n)
	}
	h.complete(m, success, uintptr(n), nil)
}

// wait has a read wait for what's typed, if that isn't there.
func (h *host) wait(m *message) {
	h.reads = append(h.reads, m)
	h.add()
}

// show shows a screen that a program made, or for 0, the first.
func (h *host) show(other uintptr) {
	h.other = other
	h.screen.another(other != 0)
	h.more.Broadcast()
}

// handleCall answers a call of the console's own. Of those that are for what's on the
// screen, it does what output that's a list of lines can have, and says it did the rest.
func (h *host) handleCall(m *message) {
	le, args, s := binary.LittleEndian, m.args(), &h.screen
	at := func(i int) int { return int(int16(le.Uint16(args[i:]))) }
	put := func(i, x, y int) {
		le.PutUint16(args[i:], uint16(x))
		le.PutUint16(args[i+2:], uint16(y))
	}
	in := h.objects[m.object].input
	switch m.call() {
	case getNumberOfInputEvents, getConsoleInput, readConsole, flushInput, writeInput:
		if !in {
			h.answer(m, badHandle, nil)
			return
		}
	case writeConsole, fillOutput, setActiveScreenBuffer, getCursorInfo, setCursorInfo, getScreenBufferInfo, setScreenBufferInfo,
		setScreenBufferSize, setCursorPosition, getLargestWindowSize, scrollScreenBuffer, setTextAttribute, setWindowInfo,
		readOutputString, writeOutput, writeOutputString, readOutput, getCurrentFont:
		if in {
			h.answer(m, badHandle, nil)
			return
		}
	}
	var out []byte
	switch m.call() {
	case writeConsole:
		text := h.read(m)
		if args[4] != 0 {
			text = narrow(text, &h.half)
		} else {
			text = h.cp[1].decode(text)
		}
		h.write(m, text)
		return
	case readConsole:
		h.wait(m)
		return
	case getConsoleInput:
		if noWait := le.Uint16(args[4:])&2 != 0; !noWait {
			h.wait(m)
			return
		}
		h.giveEvents(m)
		h.add()
		return
	case getNumberOfInputEvents:
		le.PutUint32(args, uint32(len(h.input.events)))
	case writeInput:
		var events []event
		for data := h.read(m); len(data) >= len(event{}); data = data[len(event{}):] {
			events = append(events, event(data))
		}
		le.PutUint32(args, uint32(len(events)))
		if after := args[5] != 0; !after {
			events = append(events, h.input.events...)
			h.input.events = nil
		}
		defer h.add(events...)
	case flushInput:
		h.input.drop()
		h.add()

	case getMode:
		le.PutUint32(args, h.outMode)
		if in {
			le.PutUint32(args, h.inMode)
		}
	case setMode:
		if in {
			h.inMode = le.Uint32(args)
		} else {
			h.outMode = le.Uint32(args)
		}
	case getCP:
		le.PutUint32(args, uint32(h.cp[min(args[4], 1)]))
	case setCP:
		h.cp[min(args[4], 1)] = codePage(le.Uint32(args))
	case generateCtrlEvent:
		go h.signal(le.Uint32(args), le.Uint32(args[4:]))
	case getProcessList:
		if 4*len(h.programs) <= m.room() {
			for _, p := range slices.Backward(h.programs) {
				out = le.AppendUint32(out, p.pid)
			}
		}
		le.PutUint32(args, uint32(len(h.programs)))

	case getTitle:
		title := wide(h.title)
		n := len(h.title)
		if args[4] == 0 {
			title = h.cp[1].encode(h.title)
			n = len(title)
		}
		le.PutUint32(args, uint32(n))
		out = title[:max(0, min(len(title), m.room()))]
	case setTitle:
		var title []byte
		if args[0] != 0 {
			title = narrow(h.read(m), new(rune))
		} else {
			title = h.cp[1].decode(h.read(m))
		}
		if wide := utf16.Encode([]rune(string(title))); !slices.Equal(wide, h.title) {
			h.title = wide
			s.title(string(title))
			h.more.Broadcast()
		}
	case getWindow:
		le.PutUint64(args, uint64(h.window.handle))
	case getDisplayMode, getMouseInfo:
		clear(args)

	case getCursorInfo:
		le.PutUint32(args, 25) // percent of a cell
		args[4] = 1            // it's seen
	case getScreenBufferInfo: // CONSOLE_SCREENBUFFERINFO_MSG
		clear(args)
		put(0, s.Cols, s.Rows)
		put(4, s.Shown()-1, s.Row-1)
		le.PutUint16(args[12:], s.attributes)
		put(14, s.Cols-1, s.Rows-1)
		put(18, s.Cols, s.Rows)
		le.PutUint16(args[22:], 0xf5) // a popup's colors
	case getLargestWindowSize:
		put(0, s.Cols, s.Rows)
	case setActiveScreenBuffer:
		if h.objects[m.object].other {
			h.show(m.object)
		} else {
			h.show(0)
		}
	case setTextAttribute:
		s.attributes = le.Uint16(args)
	case setCursorPosition:
		s.place(at(0), at(2))
	case fillOutput: // FILLCONSOLEOUTPUT: where, what kind, which, how many
		if kind := le.Uint32(args[4:]); kind == 1 || kind == 2 || kind == 4 { // a character
			s.fill(at(0), at(2), int(le.Uint32(args[12:])), rune(le.Uint16(args[8:])))
		}
	case scrollScreenBuffer:
		// cmd's cls scrolls all of it away.
		if all := at(0) <= 0 && at(2) <= 0 && at(4) >= s.Cols-1 && at(6) >= s.Rows-1; all && at(20) <= -s.Rows {
			s.clear()
		}
	case writeOutputString:
		kind, text := le.Uint32(args[4:]), h.read(m)
		n := len(text)
		switch kind {
		case 1:
			text = h.cp[1].decode(text)
		case 2, 4:
			n /= 2
			text = narrow(text, new(rune))
		default: // attributes
			n /= 2
			text = nil
		}
		le.PutUint32(args[8:], uint32(n))
		s.draw(at(0), at(2), string(text))
	case readOutput, readOutputString: // it isn't known
		out = make([]byte, max(0, m.room()))
	case setCursorInfo, setWindowInfo, setScreenBufferInfo, setScreenBufferSize, writeOutput:
	default:
		h.answer(m, notSupported, nil)
		return
	}
	if len(s.out) > 0 {
		h.more.Broadcast()
	}
	h.answer(m, success, out)
}
