package conhost

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What's here is from microsoft/terminal, which is under the MIT license:
// dep/Console/condrv.h and conmsgl1.h to conmsgl3.h, and src/server.

// driver is the server's side of the console's driver, \Device\ConDrv.
type driver struct {
	server    windows.Handle
	reference windows.Handle // for a program to start in this console by
	typed     windows.Handle // an event that's set while there's input
}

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

// call is which of the console's own calls it is, or 0.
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

// room is how much a program has room for.
func (m *message) room() int {
	if m.function == userDefined {
		return int(m.output) - len(m.args())
	}
	return int(m.output)
}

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
	rawWrite // WriteFile
	rawRead  // ReadFile
	userDefined
	rawFlush
)

const (
	readIO        = 0x50<<16 | 1<<2 | 2
	completeIO    = 0x50<<16 | 2<<2 | 3
	readInput     = 0x50<<16 | 3<<2 | 3
	writeToOutput = 0x50<<16 | 4<<2 | 3
	setServerInfo = 0x50<<16 | 7<<2 | 3
)

const (
	success      = 0
	alerted      = 0x101 // ^C
	unsuccessful = 0xC0000001
	badHandle    = 0xC0000008
	notSupported = 0xC00000BB
)

// The console's own calls.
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
)

func newDriver() (*driver, error) {
	d := &driver{}
	var err error
	if d.server, err = openObject(`\Device\ConDrv\Server`, 0, windows.GENERIC_ALL, 0); err != nil {
		return nil, fmt.Errorf("the console's driver: %w", err)
	}
	if d.reference, err = d.open(`\Reference`); err == nil {
		d.typed, err = windows.CreateEvent(nil, 1, 0, nil)
	}
	if err == nil {
		err = d.control(setServerInfo, unsafe.Pointer(&d.typed), uint32(unsafe.Sizeof(d.typed)), nil, 0)
	}
	if err != nil {
		for _, h := range []windows.Handle{d.server, d.reference, d.typed} {
			windows.CloseHandle(h)
		}
		return nil, fmt.Errorf("the console's driver: %w", err)
	}
	return d, nil
}

// open opens an end of ours for a program: \Input, \Output, or \Reference. The first two
// are asked of whoever serves.
func (d *driver) open(name string) (windows.Handle, error) {
	return openObject(name, d.server, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.SYNCHRONIZE, windows.FILE_SYNCHRONOUS_IO_NONALERT)
}

func openObject(name string, parent windows.Handle, access, options uint32) (windows.Handle, error) {
	path, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	about := &windows.OBJECT_ATTRIBUTES{RootDirectory: parent, ObjectName: path, Attributes: windows.OBJ_CASE_INSENSITIVE}
	about.Length = uint32(unsafe.Sizeof(*about))
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, access, about, &status, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, options, 0, 0)
	return handle, err
}

// control asks the driver something. Several may at once, so each has its own event.
func (d *driver) control(code uint32, in unsafe.Pointer, inSize uint32, out unsafe.Pointer, outSize uint32) error {
	done, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(done)
	overlapped := &windows.Overlapped{HEvent: done}
	err = windows.DeviceIoControl(d.server, code, (*byte)(in), inSize, (*byte)(out), outSize, nil, overlapped)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		var n uint32
		err = windows.GetOverlappedResult(d.server, overlapped, &n, true)
	}
	runtime.KeepAlive(overlapped)
	return err
}

// next waits for a message. There are no more once nothing has this console.
func (d *driver) next() (*message, error) {
	m := new(message)
	return m, d.control(readIO, nil, 0, unsafe.Pointer(m), uint32(unsafe.Sizeof(*m)))
}

// read is what a message came with, past a call's arguments. A program that has gone
// since has none, here and as it's answered.
func (d *driver) read(m *message) []byte {
	offset := uint32(0)
	if m.function == userDefined {
		offset = 8 + uint32(len(m.args()))
	}
	if m.input <= offset {
		return nil
	}
	return d.readAt(m, offset, m.input-offset)
}

func (d *driver) readAt(m *message, offset, size uint32) []byte {
	buf := make([]byte, size)
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&buf[0])
	op := &operation{m.id, data{unsafe.Pointer(&buf[0]), size, offset}}
	if d.control(readInput, unsafe.Pointer(op), uint32(unsafe.Sizeof(*op)), nil, 0) != nil {
		return nil
	}
	return buf
}

// answer ends a request: with its arguments, as they are now, and what it reads.
func (d *driver) answer(m *message, status uintptr, out []byte) {
	d.complete(m, status, uintptr(len(out)), out)
}

// complete is for one where the information isn't how much it reads.
func (d *driver) complete(m *message, status, information uintptr, out []byte) {
	var pin runtime.Pinner
	defer pin.Unpin()
	c := &completion{id: m.id, status: status, information: information}
	if m.function == userDefined && len(m.args()) > 0 {
		pin.Pin(m)
		c.data = data{unsafe.Pointer(&m.args()[0]), uint32(len(m.args())), 0}
	}
	if len(out) > 0 {
		pin.Pin(&out[0])
		all := data{unsafe.Pointer(&out[0]), uint32(len(out)), c.size}
		if m.function == connect {
			c.data = all
		} else {
			op := &operation{m.id, all}
			d.control(writeToOutput, unsafe.Pointer(op), uint32(unsafe.Sizeof(*op)), nil, 0)
		}
	}
	d.control(completeIO, unsafe.Pointer(c), uint32(unsafe.Sizeof(*c)), nil, 0)
}
