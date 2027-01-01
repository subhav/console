package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// inside runs in the terminal, as a console would have to have something do: it
// starts the shell with the terminal as stdin and stdout, and a pipe as stderr,
// which one started in a ConPTY can't be given; and being in its console, it can
// say what goes on there.
//
// args are the pipes for stderr and for what goes on, one for stdin or "-" for the
// terminal, and the shell's command.
func inside(args []string) {
	signal.Notify(make(chan os.Signal, 1), os.Interrupt) // ^C is for the others
	open := func(name string, flag int) *os.File {
		f, err := os.OpenFile(name, flag, 0)
		if err != nil {
			fmt.Println("inside:", name, err)
			os.Exit(99)
		}
		return f
	}
	in, out := open("CONIN$", os.O_RDWR), open("CONOUT$", os.O_RDWR)
	stderr, watch := open(args[0], os.O_WRONLY), open(args[1], os.O_WRONLY)
	cmd := exec.Command(args[3], args[4:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, stderr
	if args[2] != "-" {
		cmd.Stdin = open(args[2], os.O_RDONLY)
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("inside:", err)
		os.Exit(98)
	}
	go func() {
		last := ""
		for ; ; time.Sleep(20 * time.Millisecond) {
			if now := state(in, out); now != last {
				fmt.Fprintln(watch, now)
				last = now
			}
		}
	}()
	cmd.Wait()
	os.Exit(cmd.ProcessState.ExitCode())
}

var (
	getConsoleProcessList    = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	ntQueryInformationThread = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationThread")
)

// state is the console's modes, and what runs in it, as a line.
func state(in, out *os.File) string {
	var inMode, outMode uint32
	windows.GetConsoleMode(windows.Handle(in.Fd()), &inMode)
	windows.GetConsoleMode(windows.Handle(out.Fd()), &outMode)
	var flags []string
	for _, f := range []struct {
		name string
		bit  uint32
	}{{"processed", windows.ENABLE_PROCESSED_INPUT}, {"line", windows.ENABLE_LINE_INPUT}, {"echo", windows.ENABLE_ECHO_INPUT}, {"vt", windows.ENABLE_VIRTUAL_TERMINAL_INPUT}} {
		if inMode&f.bit != 0 {
			flags = append(flags, f.name)
		}
	}
	pids := make([]uint32, 64)
	n, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	pids = pids[:min(int(n), len(pids))]
	slices.Sort(pids)
	names, threads := processes()
	var running []string
	for _, pid := range pids {
		if pid != uint32(os.Getpid()) {
			running = append(running, names[pid]+reads(threads[pid]))
		}
	}
	return fmt.Sprintf("in[%s] out[%#x] %s", strings.Join(flags, " "), outMode, strings.Join(running, ", "))
}

// processes are the names of those there are, and their threads.
func processes() (names map[uint32]string, threads map[uint32][]uint32) {
	names, threads = map[uint32]string{}, map[uint32][]uint32{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS|windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	p := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snap, &p); err == nil; err = windows.Process32Next(snap, &p) {
		names[p.ProcessID] = windows.UTF16ToString(p.ExeFile[:])
	}
	t := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err := windows.Thread32First(snap, &t); err == nil; err = windows.Thread32Next(snap, &t) {
		threads[t.OwnerProcessID] = append(threads[t.OwnerProcessID], t.ThreadID)
	}
	return
}

// reads says which of a process's threads wait in the system calls a console is
// read by, to see whether a program that waits for input can be told: " (reads
// 7:54)" is system call 7 (NtDeviceIoControlFile), on handle 0x54.
func reads(threads []uint32) string {
	var in []string
	for _, id := range threads {
		h, err := windows.OpenThread(windows.THREAD_QUERY_INFORMATION|windows.THREAD_GET_CONTEXT, false, id)
		if err != nil {
			continue
		}
		var last struct {
			arg    uintptr
			number uint16
			_      [3]uint16
			waited uint64
		}
		const threadLastSystemCall = 21
		for _, size := range []uintptr{24, 16} {
			status, _, _ := ntQueryInformationThread.Call(uintptr(h), threadLastSystemCall, uintptr(unsafe.Pointer(&last)), size, 0)
			if status == 0 {
				if last.number == 6 || last.number == 7 { // NtReadFile, or that
					in = append(in, fmt.Sprintf("%d:%x", last.number, last.arg))
				}
				break
			}
		}
		windows.CloseHandle(h)
	}
	if in == nil {
		return ""
	}
	slices.Sort(in)
	return " (reads " + strings.Join(in, " ") + ")"
}
