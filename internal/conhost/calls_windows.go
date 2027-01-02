package conhost

import (
	"encoding/binary"
	"slices"
	"unicode/utf16"
	"unsafe"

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
		asked := (*createInfo)(unsafe.Pointer(&m.body))
		reads := asked.access&(windows.GENERIC_READ|windows.GENERIC_WRITE) == windows.GENERIC_READ
		h.complete(m, success, h.name(object{input: asked.kind == currentInput || asked.kind == generic && reads, other: asked.kind == newOutput}), nil)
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
	about := new(connectInfo)
	if !h.readAt(m, 0, bytesOf(about)) {
		h.answer(m, unsuccessful, nil)
		return
	}
	h.last++
	p := &program{name: h.last, pid: uint32(m.process), group: about.group}
	h.programs = append(h.programs, p)
	if about.consoleApp != 0 {
		h.window.announce(p.pid, uint32(m.object), len(h.programs) == 1)
	}
	h.answer(m, success, bytesOf(&connection{process: p.name, input: h.name(object{input: true}), output: h.name(object{})}))
}

// write writes a program's output.
func (h *host) write(m *message, text []byte) {
	h.trace("write %q", text)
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
		argsAs[writeConsoleArgs](m).n = n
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

func at(x, y int) point { return point{int16(x), int16(y)} }

// bytesOf is what v is made of.
func bytesOf[T any](v *T) []byte { return unsafe.Slice((*byte)(unsafe.Pointer(v)), unsafe.Sizeof(*v)) }

// handleCall answers a call of the console's own. Of those that are for what's on the
// screen, it does what output that's a list of lines can have, and says it did the rest.
func (h *host) handleCall(m *message) {
	s := &h.screen
	in := h.objects[m.object].input
	switch m.call() {
	case getNumberOfInputEvents, getConsoleInput, readConsole, flushInput, writeInput:
		if !in {
			h.answer(m, badHandle, nil)
			return
		}
	case writeConsole, fillOutput, setActiveScreenBuffer, getCursorInfo, setCursorInfo, getScreenBufferInfo, setScreenBufferInfo,
		setScreenBufferSize, setCursorPosition, getLargestWindowSize, scrollScreenBuffer, setTextAttribute, setWindowInfo,
		readOutputString, writeConsoleOutput, writeOutputString, readOutput, getCurrentFont:
		if in {
			h.answer(m, badHandle, nil)
			return
		}
	}
	var out []byte
	switch m.call() {
	case writeConsole:
		text := h.read(m)
		if argsAs[writeConsoleArgs](m).wide != 0 {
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
		if argsAs[getConsoleInputArgs](m).flags&noWait == 0 {
			h.wait(m)
			return
		}
		h.giveEvents(m)
		h.add()
		return
	case getNumberOfInputEvents:
		argsAs[countArgs](m).n = uint32(len(h.input.events))
	case writeInput:
		args := argsAs[writeInputArgs](m)
		var events []event
		for data := h.read(m); len(data) >= len(event{}); data = data[len(event{}):] {
			events = append(events, event(data))
		}
		args.n = uint32(len(events))
		if args.append == 0 {
			events = append(events, h.input.events...)
			h.input.events = nil
		}
		defer h.add(events...)
	case flushInput:
		h.input.drop()
		h.add()

	case getMode:
		argsAs[modeArgs](m).mode = h.outMode
		if in {
			argsAs[modeArgs](m).mode = h.inMode
		}
	case setMode:
		if in {
			h.inMode = argsAs[modeArgs](m).mode
		} else {
			h.outMode = argsAs[modeArgs](m).mode
		}
	case getCP:
		args := argsAs[cpArgs](m)
		args.page = uint32(h.cp[min(args.output, 1)])
	case setCP:
		args := argsAs[cpArgs](m)
		h.cp[min(args.output, 1)] = codePage(args.page)
	case generateCtrlEvent:
		args := argsAs[ctrlEventArgs](m)
		go h.signal(args.event, args.group)
	case getProcessList:
		if 4*len(h.programs) <= m.room() {
			for _, p := range slices.Backward(h.programs) {
				out = binary.LittleEndian.AppendUint32(out, p.pid)
			}
		}
		argsAs[countArgs](m).n = uint32(len(h.programs))

	case getTitle:
		args, title := argsAs[getTitleArgs](m), wide(h.title)
		n := len(h.title)
		if args.wide == 0 {
			title = h.cp[1].encode(h.title)
			n = len(title)
		}
		args.n = uint32(n)
		out = title[:max(0, min(len(title), m.room()))]
	case setTitle:
		var title []byte
		if argsAs[setTitleArgs](m).wide != 0 {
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
		argsAs[windowArgs](m).window = uint64(h.window.handle)
	case getDisplayMode, getMouseInfo:
		clear(m.args())

	case getCursorInfo:
		*argsAs[cursorInfoArgs](m) = cursorInfoArgs{size: 25, visible: 1}
	case getScreenBufferInfo:
		*argsAs[screenInfoArgs](m) = screenInfoArgs{
			size:       at(s.Cols, s.Rows),
			cursor:     at(s.Shown()-1, s.Row-1),
			attributes: s.attributes,
			window:     at(s.Cols-1, s.Rows-1),
			maxWindow:  at(s.Cols, s.Rows),
			popup:      0xf5, // magenta on white
		}
	case getLargestWindowSize:
		argsAs[pointArgs](m).at = at(s.Cols, s.Rows)
	case setActiveScreenBuffer:
		if h.objects[m.object].other {
			h.show(m.object)
		} else {
			h.show(0)
		}
	case setTextAttribute:
		s.attributes = argsAs[attributeArgs](m).attributes
	case setCursorPosition:
		to := argsAs[pointArgs](m).at
		s.place(int(to.x), int(to.y))
	case fillOutput:
		if args := argsAs[fillOutputArgs](m); args.kind != attributes {
			s.fill(int(args.at.x), int(args.at.y), int(args.n), rune(args.element))
		}
	case scrollScreenBuffer:
		// cmd's cls scrolls all of it away.
		args := argsAs[scrollArgs](m)
		all := args.area.left <= 0 && args.area.top <= 0 && int(args.area.right) >= s.Cols-1 && int(args.area.bottom) >= s.Rows-1
		if all && int(args.to.y) <= -s.Rows {
			s.clear()
		}
	case writeOutputString:
		args, text := argsAs[outputStringArgs](m), h.read(m)
		n := len(text)
		switch args.kind {
		case ansiText:
			text = h.cp[1].decode(text)
		case wideText, wideTextRaw:
			n /= 2
			text = narrow(text, new(rune))
		default: // attributes
			n /= 2
			text = nil
		}
		args.n = uint32(n)
		s.draw(int(args.at.x), int(args.at.y), string(text))
	case readOutput, readOutputString: // it isn't known
		out = make([]byte, max(0, m.room()))
	case setCursorInfo, setWindowInfo, setScreenBufferInfo, setScreenBufferSize, writeConsoleOutput:
	default:
		h.answer(m, notSupported, nil)
		return
	}
	if len(s.out) > 0 {
		h.more.Broadcast()
	}
	h.answer(m, success, out)
}
