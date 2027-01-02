package conhost

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A window is the console's, though it's never shown: MSYS2's programs take a console
// without one for none, and ^C is by its leave.
type window struct {
	handle uintptr
	thread uint32
}

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	createWindowEx    = user32.NewProc("CreateWindowExW")
	getMessage        = user32.NewProc("GetMessageW")
	dispatchMessage   = user32.NewProc("DispatchMessageW")
	postThreadMessage = user32.NewProc("PostThreadMessageW")
	vkKeyScan         = user32.NewProc("VkKeyScanW")
)

// keyFor is the user's layout.
func keyFor(c uint16) uint16 {
	key, _, _ := vkKeyScan.Call(uintptr(c))
	return uint16(key)
}

// newWindow makes one, and has a thread answer what it's sent.
func newWindow() *window {
	made := make(chan *window)
	go func() {
		runtime.LockOSThread() // and it ends with this
		class, _ := windows.UTF16PtrFromString("STATIC")
		const messageOnly = ^uintptr(2) // HWND_MESSAGE
		handle, _, _ := createWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
		made <- &window{handle, windows.GetCurrentThreadId()}
		var msg [64]byte
		for {
			if more, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(more) <= 0 {
				return
			}
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	return <-made
}

func (w *window) close() {
	const quit = 0x12 // WM_QUIT
	postThreadMessage.Call(uintptr(w.thread), quit, 0, 0)
}

// announce tells Windows of a program that's in the console, as conhost does. The first
// has the window count as its own.
func (w *window) announce(pid, thread uint32, first bool) {
	control(notifyConsoleApplication, &consoleProcess{pid, 1})
	if first {
		control(setWindowOwner, &windowOwner{w.handle, pid, thread})
	}
}

// tell has Windows tell a program of an event, as ^C is.
func (w *window) tell(pid, event uint32) {
	control(endTask, &consoleTask{uintptr(pid), w.handle, event, 1 << event})
}
