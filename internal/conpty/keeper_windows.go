package conpty

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/raggedy/console/internal/posix"
	"github.com/raggedy/console/internal/terminal"
)

// keeperName is the name the keeper is run by, which is all that tells it from the
// program it is.
const keeperName = "console-keeper"

// KeeperInvoked reports whether this program was run as the keeper of a shell's
// console. A program that starts shells has to run KeeperMain then.
func KeeperInvoked() bool { return len(os.Args) > 0 && os.Args[0] == keeperName }

// sight is what the keeper sees in its console.
type sight struct {
	terminal.State
	Programs []int // running in it, but for the shell and the keeper, first to last
	Posix    bool  // whether the modes are those of a program on a posix
}

// KeeperMain is the keeper: the first program in a shell's console, and in it until
// the shell exits, with whose status it does too. It starts the shell, with the
// console as stdin and stdout and a pipe as stderr, which a program that's started
// in a new console can't be given; and says what goes on there.
//
// Its arguments are how many pipes it's given; their handles: of those by which it's
// asked and answers, of the one for stderr, and of any for stdin, in place of the
// console; and then the shell and its arguments.
func KeeperMain() int {
	signal.Notify(make(chan os.Signal, 1), os.Interrupt) // ^C is for the others
	fail := func(err error) int {
		fmt.Println("console-keeper:", err)
		return 127
	}
	n, err := strconv.Atoi(os.Args[1])
	if err != nil {
		return fail(err)
	}
	pipes, command := make([]*os.File, n), os.Args[2+n:]
	for i := range pipes {
		h, err := strconv.ParseUint(os.Args[2+i], 10, 64)
		if err != nil {
			return fail(err)
		}
		windows.SetHandleInformation(windows.Handle(h), windows.HANDLE_FLAG_INHERIT, 0)
		pipes[i] = os.NewFile(uintptr(h), "pipe")
	}
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return fail(err)
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return fail(err)
	}
	k := &keeping{in: windows.Handle(in.Fd()), out: windows.Handle(out.Fd()), screen: out}
	k.prepare()
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, pipes[2]
	if n > 3 {
		cmd.Stdin = pipes[3]
	}
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	for _, p := range pipes[2:] {
		p.Close()
	}
	k.shell = uint32(cmd.Process.Pid)
	k.posix = posix.Of(command[0])
	go func() {
		tell := json.NewEncoder(pipes[1])
		for asked := bufio.NewScanner(pipes[0]); asked.Scan(); {
			what := asked.Text()
			switch what {
			case "save":
				k.save()
			case "reset":
				k.reset()
			case "type": // lines may be a password now; keys go as they are
				if k.modes != nil && k.modes.Last().Lines {
					k.modes.Look()
				}
			case "interrupt":
				if k.modes != nil {
					k.modes.Look()
				}
			}
			seen := k.look()
			if what == "interrupt" && k.modes != nil && seen.Signals {
				k.interrupt()
			}
			tell.Encode(seen)
		}
	}()
	cmd.Wait()
	return cmd.ProcessState.ExitCode()
}

// keeping is a keeper's console.
type keeping struct {
	in, out         windows.Handle
	screen          *os.File // out
	inMode, outMode uint32   // at first
	shell           uint32
	ours            []uint32     // other processes of the shell's, and ours
	posix           *posix.Posix // that the shell is on, or nil
	modes           *posix.Modes // for a shell that is
	before          []uint32     // what ran in the console as the command began
}

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	getConsoleProcessList    = kernel32.NewProc("GetConsoleProcessList")
	setConsoleTitle          = kernel32.NewProc("SetConsoleTitleW")
	setConsoleCtrlHandler    = kernel32.NewProc("SetConsoleCtrlHandler")
	queryThreadCycleTime     = kernel32.NewProc("QueryThreadCycleTime")
	ntQueryInformationThread = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationThread")
)

// prepare has the console as programs should find it.
func (k *keeping) prepare() {
	const utf8 = 65001 // and not a code page of DOS's
	windows.SetConsoleCP(utf8)
	windows.SetConsoleOutputCP(utf8)
	// PowerShell puts back the title it found after each program, which was our
	// path.
	var none uint16
	setConsoleTitle.Call(uintptr(unsafe.Pointer(&none)))
	// A program inherits whether ^C is ignored, as it may be here.
	setConsoleCtrlHandler.Call(0, 0)
	windows.GetConsoleMode(k.in, &k.inMode)
	windows.GetConsoleMode(k.out, &k.outMode)
	k.outMode |= windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	windows.SetConsoleMode(k.out, k.outMode)
}

// reset undoes what a command did to the console, and drops what was typed to it.
func (k *keeping) reset() {
	windows.SetConsoleMode(k.in, k.inMode)
	windows.SetConsoleMode(k.out, k.outMode)
	windows.FlushConsoleInputBuffer(k.in)
	k.before = processes()
	if k.modes != nil {
		k.modes.Reset()
	}
}

// interrupt has the posix signal the command: the last job it started, or if there's
// none, the shell itself.
func (k *keeping) interrupt() {
	var programs []int
	for _, pid := range processes() {
		if !slices.Contains(k.ours, pid) && !slices.Contains(k.before, pid) {
			programs = append(programs, int(pid))
		}
	}
	k.modes.Interrupt(programs)
}

// save is once the shell is ready: what runs in the console is of the shell then.
func (k *keeping) save() {
	if k.modes != nil {
		k.modes.Save()
	}
	k.ours = processes()
	if k.posix == nil || k.modes != nil {
		return
	}
	modes, pid, err := k.posix.StartModes(func(program string, args []string, stdin, stdout *os.File) (int, error) {
		cmd := exec.Command(program, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, k.screen
		err := cmd.Start()
		if err != nil {
			return 0, err
		}
		return cmd.Process.Pid, nil
	})
	if err == nil {
		k.modes, k.ours = modes, append(k.ours, uint32(pid))
	}
}

// processes are those in the console, first to last.
func processes() []uint32 {
	pids := make([]uint32, 256)
	n, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if int(n) > len(pids) {
		n = 0
	}
	pids = pids[:n]
	slices.Reverse(pids)
	return pids
}

func (k *keeping) look() sight {
	var mode uint32
	windows.GetConsoleMode(k.in, &mode)
	s := sight{State: terminal.State{
		Echo:    mode&windows.ENABLE_ECHO_INPUT != 0,
		Lines:   mode&windows.ENABLE_LINE_INPUT != 0,
		Signals: mode&windows.ENABLE_PROCESSED_INPUT != 0,
	}}
	// A posix has the console send it all as keys, but while Windows' programs run.
	if k.modes != nil && mode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0 && !s.Lines {
		s.State, s.Posix = k.modes.Lately(), true
	}
	pids := processes()
	for _, pid := range pids {
		if pid != k.shell && pid != uint32(os.Getpid()) && !slices.Contains(k.ours, pid) {
			s.Programs = append(s.Programs, int(pid))
		}
	}
	if len(s.Programs) > 0 {
		s.Front = s.Programs[0]
	}
	s.Reading = s.Lines && reading(pids)
	return s
}

// reading reports whether any of the processes waits to read a console: whether one
// of its threads is in the system call for that, and hasn't run at all a moment later.
// Others made by it are short, though there may be one after another, as by a shell
// that prints.
func reading(pids []uint32) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	t := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err := windows.Thread32First(snap, &t); err == nil; err = windows.Thread32Next(snap, &t) {
		if t.OwnerProcessID == uint32(os.Getpid()) || !slices.Contains(pids, t.OwnerProcessID) {
			continue
		}
		if ran, ok := threadAsks(t.ThreadID); ok {
			time.Sleep(10 * time.Millisecond)
			if since, ok := threadAsks(t.ThreadID); ok && since == ran {
				return true
			}
		}
	}
	return false
}

// threadAsks reports whether a thread is in the system call by which a console is asked
// for anything, and how long it has run, in cycles.
func threadAsks(id uint32) (cycles uint64, ok bool) {
	thread, err := windows.OpenThread(windows.THREAD_QUERY_INFORMATION|windows.THREAD_GET_CONTEXT, false, id)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(thread)
	var last struct { // THREAD_LAST_SYSCALL_INFORMATION
		firstArgument uintptr
		number        uint16
		waited        uint64
	}
	const threadLastSystemCall = 21
	status, _, _ := ntQueryInformationThread.Call(uintptr(thread), threadLastSystemCall, uintptr(unsafe.Pointer(&last)), unsafe.Sizeof(last), 0)
	got, _, _ := queryThreadCycleTime.Call(uintptr(thread), uintptr(unsafe.Pointer(&cycles)))
	const ntDeviceIoControlFile = 7
	return cycles, status == 0 && got != 0 && last.number == ntDeviceIoControlFile
}
