package conhost

import "unsafe"

// consoleControl is a call of user32's by which conhost tells Windows of a console, and
// has it send ^C. This file is what we take to be so of that: Microsoft doesn't document it
// either, but conhost's source has it, in src/host/conwinuserrefs.h and
// src/interactivity/win32/ConsoleControl.cpp.
var consoleControl = user32.NewProc("ConsoleControl")

// What it's for: ControlType, in src/interactivity/inc/IConsoleControl.hpp.
const (
	notifyConsoleApplication = 1 // with a consoleProcess
	setWindowOwner           = 6 // with a windowOwner
	endTask                  = 7 // with a consoleTask
)

// consoleProcess is a process that's in a console: CONSOLE_PROCESS_INFO.
type consoleProcess struct {
	pid   uint32
	flags uint32 // CPI_NEWPROCESSWINDOW, 1
}

// windowOwner has a console's window count as a program's: CONSOLEWINDOWOWNER.
type windowOwner struct {
	window      uintptr
	pid, thread uint32
}

// consoleTask has a program be sent an event, such as ^C: CONSOLEENDTASK.
type consoleTask struct {
	pid, window uintptr
	event       uint32 // windows.CTRL_C_EVENT, say
	flags       uint32 // a bit for the event: 1<<event, for ^C, ^Break and closing
}

func control[T any](what uintptr, about *T) {
	consoleControl.Call(what, uintptr(unsafe.Pointer(about)), unsafe.Sizeof(*about))
}
