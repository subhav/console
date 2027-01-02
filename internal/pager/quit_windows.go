package pager

import (
	"os"
	"strconv"

	"golang.org/x/sys/windows"
)

// eventName names the event that asks process pid to quit, as Windows has no
// signal for that.
func eventName(pid int) *uint16 {
	name, _ := windows.UTF16PtrFromString(`Local\raggedy-console-pager-` + strconv.Itoa(pid))
	return name
}

// Quit asks the pager that's process pid to quit.
func Quit(pid int) {
	if h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, eventName(pid)); err == nil {
		windows.SetEvent(h)
		windows.CloseHandle(h)
	}
}

// asked is sent to when this one is.
func asked() <-chan struct{} {
	quit := make(chan struct{}, 1)
	h, err := windows.CreateEvent(nil, 1, 0, eventName(os.Getpid()))
	if err != nil {
		return quit
	}
	go func() {
		windows.WaitForSingleObject(h, windows.INFINITE)
		quit <- struct{}{}
	}()
	return quit
}

// terminal reports whether f is a console, which it then has take escape sequences.
func terminal(f *os.File) bool {
	var mode uint32
	h := windows.Handle(f.Fd())
	if windows.GetConsoleMode(h, &mode) != nil {
		return false
	}
	windows.SetConsoleMode(h, mode|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	return true
}
