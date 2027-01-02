package conhost

import (
	"encoding/binary"
	"unsafe"
)

// This file is what Windows expects of a console host: what its driver, \Device\ConDrv,
// and the programs in a console say to us by it, and how we answer. It's all that we take
// to be so of that, with consolecontrol_windows.go; nothing here does anything. Microsoft
// doesn't document it, but conhost's source has it, under the MIT license
// (github.com/microsoft/terminal): dep/Console/condrv.h for the driver, conmsgl1.h to
// conmsgl3.h for the calls. The comments have its names, to look for there.
//
// A host opens serverName, which makes a console, and tells the driver of an event that's
// set while there's input (setServerInfo). Then it asks for messages (readIO) and answers
// each (completeIO), in any order; an answer may also go with asking for the next. What a
// message comes with, and what's read by it, are asked for and given apart (readInput,
// writeOutput).

// Names to open, all but the first relative to the server.
const (
	serverName    = `\Device\ConDrv\Server`
	referenceName = `\Reference` // for a program to start in this console by
	inputName     = `\Input`
	outputName    = `\Output`
)

// consoleReference is the attribute that starts a program in the console that a reference
// is to: PROC_THREAD_ATTRIBUTE_CONSOLE_REFERENCE, in src/server/winbasep.h.
const consoleReference = 10 | 0x20000

// What's asked of the driver: IOCTL_CONDRV_*.
const (
	readIO        = 0x50<<16 | 1<<2 | 2 // with a completion, or nothing; gives a message
	completeIO    = 0x50<<16 | 2<<2 | 3 // with a completion
	readInput     = 0x50<<16 | 3<<2 | 3 // with an operation
	writeOutput   = 0x50<<16 | 4<<2 | 3 // with an operation
	setServerInfo = 0x50<<16 | 7<<2 | 3 // with the event's handle
)

// What a message is for: CONSOLE_IO_*.
const (
	connect      = 1 + iota // a process is in the console; its input is a connectInfo
	disconnect              // it has gone
	createObject            // it opens an end; the body is a createInfo
	closeObject
	rawWrite    // WriteFile
	rawRead     // ReadFile
	userDefined // a call of the console's own; the body has which, and its arguments
	rawFlush
)

// A luid names a message: LUID.
type luid struct {
	low  uint32
	high int32
}

// A descriptor begins each message: CD_IO_DESCRIPTOR.
type descriptor struct {
	id              luid
	process, object uintptr // as we named them, but for connect: a process's id and a thread's
	function        uint32
	input, output   uint32 // sizes: of what it comes with, and of the room for an answer
	_               uint32
}

// A message is what the driver gives us, and, for a call, our answer's arguments.
type message struct {
	descriptor
	body [256]byte
}

// call is which of the console's own calls it is, or 0. Its number and its arguments' size
// begin the body, and they follow: CONSOLE_MSG_HEADER.
func (m *message) call() uint32 {
	if m.function != userDefined {
		return 0
	}
	return binary.LittleEndian.Uint32(m.body[0:])
}

// args are a call's arguments, to read and to answer by. What it reads or writes is past
// those, in what the message comes with, and in what's answered.
func (m *message) args() []byte {
	size := binary.LittleEndian.Uint32(m.body[4:])
	return m.body[8 : 8+min(size, 200)]
}

// argsAs is a call's arguments as they're laid out, one of the *Args below.
func argsAs[T any](m *message) *T { return (*T)(unsafe.Pointer(&m.body[8])) }

// room is how much a program has room for.
func (m *message) room() int {
	if m.function == userDefined {
		return int(m.output) - len(m.args())
	}
	return int(m.output)
}

// data is a part of what a message reads or writes, and where it goes or comes from:
// CD_IO_BUFFER_DESCRIPTOR.
type data struct {
	at           unsafe.Pointer
	size, offset uint32
}

// An operation reads or writes that: CD_IO_OPERATION.
type operation struct {
	id luid
	data
}

// A completion answers a message: CD_IO_COMPLETE.
type completion struct {
	id          luid
	status      uintptr
	information uintptr // how much was read or written, or for createObject, its name
	data                // a call's arguments, or for connect, a connection
}

// Statuses to answer with: NTSTATUS.
const (
	success      = 0
	alerted      = 0x101 // ^C ended it
	unsuccessful = 0xC0000001
	badHandle    = 0xC0000008
	notSupported = 0xC00000BB
)

// A boolean is a BOOLEAN: any but 0 is true.
type boolean uint8

type point struct{ x, y int16 } // COORD

type rect struct{ left, top, right, bottom int16 } // SMALL_RECT

// connectInfo is of a process that has come: CONSOLE_SERVER_MSG.
type connectInfo struct {
	icon, hotKey, startupFlags uint32
	fill, showWindow           uint16
	screen, window, origin     point
	group                      uint32
	consoleApp, visible        boolean
	titleSize                  uint16
	title                      [261]uint16
	programSize                uint16
	program                    [128]uint16
	folderSize                 uint16
	folder                     [261]uint16
}

// A connection is our names for a process, and its first ends: CD_CONNECTION_INFORMATION.
type connection struct{ process, input, output uintptr }

// createInfo is of an end to open: CD_CREATE_OBJECT_INFORMATION.
type createInfo struct {
	kind, share, access uint32
}

// Its kinds: CD_IO_OBJECT_TYPE_*.
const (
	currentInput  = 1 + iota
	currentOutput // the first screen, or the one shown
	newOutput     // a screen of its own
	generic       // CON, by what it's for
)

// The console's own calls: CONSOLE_API_NUMBER_L1, 2 and 3.
const (
	getCP = 1<<24 + iota
	getMode
	setMode
	getNumberOfInputEvents
	getConsoleInput
	readConsole
	writeConsole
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
	writeConsoleOutput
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
)

// Their arguments, of those whose arguments we read or answer: CONSOLE_*_MSG.

type cpArgs struct { // getCP, setCP
	page   uint32
	output boolean
}

type modeArgs struct{ mode uint32 } // getMode, setMode

type countArgs struct{ n uint32 } // getNumberOfInputEvents, getProcessList

type getConsoleInputArgs struct {
	n     uint32 // records read
	flags uint16
	wide  boolean
}

// Its flags: CONSOLE_READ_*, in ntcon.h.
const (
	peek   = 1 // leave them there
	noWait = 2
)

type readConsoleArgs struct {
	wide       boolean
	endsByZ    boolean // ^Z at the start of a line is the end
	nameSize   uint16
	initial    uint32
	wakeupMask uint32
	keyState   uint32
	n          uint32 // bytes read
}

type writeConsoleArgs struct {
	n    uint32 // bytes written
	wide boolean
}

type fillOutputArgs struct {
	at      point
	kind    uint32
	element uint16
	n       uint32
}

// What's in a fillOutputArgs or an outputStringArgs: CONSOLE_ASCII and so on.
const (
	ansiText = 1 + iota
	wideText
	attributes
	wideTextRaw // CONSOLE_FALSE_UNICODE
)

type ctrlEventArgs struct{ event, group uint32 } // generateCtrlEvent

type cursorInfoArgs struct {
	size    uint32 // percent of a cell
	visible boolean
}

type screenInfoArgs struct {
	size, cursor, scroll point
	attributes           uint16
	window, maxWindow    point // as its last column and row; and as its size
	popup                uint16
	fullScreen           boolean
	colors               [16]uint32
}

type pointArgs struct{ at point } // setCursorPosition, getLargestWindowSize

type scrollArgs struct {
	area, clip rect
	clips      boolean
	wide       boolean
	to         point
	char, attr uint16
}

type attributeArgs struct{ attributes uint16 } // setTextAttribute

type outputStringArgs struct { // writeOutputString
	at   point
	kind uint32
	n    uint32
}

type writeInputArgs struct {
	n      uint32
	wide   boolean
	append boolean
}

type getTitleArgs struct {
	n              uint32 // its length
	wide, original boolean
}

type setTitleArgs struct{ wide boolean }

type windowArgs struct{ window uint64 } // getWindow
