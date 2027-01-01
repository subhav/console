package shell

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// keeperName is the name the keeper is run by, which is all that tells it from the
// program it is.
const keeperName = "console-keeper"

// KeeperInvoked reports whether this program was run as the keeper of a shell's
// console. A program that starts shells has to run KeeperMain then.
func KeeperInvoked() bool { return len(os.Args) > 0 && os.Args[0] == keeperName }

// sight is what the keeper sees in its console.
type sight struct {
	Modes    uint32    // of input
	Programs []program // running in it, but for the shell and the keeper, first to last
	Reading  bool      // whether one, or the shell, waits to read from it
}

type program struct {
	PID  int
	Name string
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
	k := &keeping{in: windows.Handle(in.Fd()), out: windows.Handle(out.Fd())}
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
	go func() {
		tell := json.NewEncoder(pipes[1])
		for asked := bufio.NewScanner(pipes[0]); asked.Scan(); {
			what, file, _ := strings.Cut(asked.Text(), " ")
			switch what {
			case "save":
				k.save(file)
			case "reset":
				k.reset()
			}
			tell.Encode(k.look())
		}
	}()
	cmd.Wait()
	return cmd.ProcessState.ExitCode()
}

// keeping is a keeper's console.
type keeping struct {
	in, out         windows.Handle
	inMode, outMode uint32 // at first
	shell           uint32
	ours            []uint32 // other processes of the shell's, and ours
	msys            *msys    // or nil
}

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	getConsoleProcessList    = kernel32.NewProc("GetConsoleProcessList")
	setConsoleTitle          = kernel32.NewProc("SetConsoleTitleW")
	setConsoleCtrlHandler    = kernel32.NewProc("SetConsoleCtrlHandler")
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
	if k.msys != nil {
		k.msys.tell("reset")
	}
}

// save is once the shell is ready: what runs in the console is of the shell then. One
// on the MSYS2 runtime has modes of its own, for a script to tell us of: termios.pl.
func (k *keeping) save(script string) {
	k.ours = processes()
	if script == "" {
		return
	}
	m, err := startMSYS(script)
	if err != nil {
		return // without perl: programs then seem to read keys
	}
	k.msys = m
	k.ours = append(k.ours, uint32(m.cmd.Process.Pid))
	m.tell("save")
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
	var s sight
	windows.GetConsoleMode(k.in, &s.Modes)
	// The runtime has the console send it all as keys, but while Windows' programs run.
	if k.msys != nil && s.Modes&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0 && s.Modes&windows.ENABLE_LINE_INPUT == 0 {
		s.Modes = k.msys.tell("look")
	}
	pids := processes()
	for _, pid := range pids {
		if pid != k.shell && pid != uint32(os.Getpid()) && !slices.Contains(k.ours, pid) {
			s.Programs = append(s.Programs, program{int(pid), processName(int(pid))})
		}
	}
	if s.Modes&windows.ENABLE_LINE_INPUT != 0 {
		s.Reading = reading(pids)
	}
	return s
}

// msys is termios.pl, as it runs.
type msys struct {
	cmd     *exec.Cmd
	ask     io.Writer
	answers *bufio.Reader
}

func startMSYS(script string) (*msys, error) {
	perl, err := Find("perl")
	if err != nil {
		return nil, err
	}
	m := &msys{cmd: exec.Command(perl, script)}
	// It has the console as its stderr, without which it has no terminal.
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer console.Close()
	m.cmd.Stderr = console
	if m.ask, err = m.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	out, err := m.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	m.answers = bufio.NewReader(out)
	return m, m.cmd.Start()
}

// tell has it do something, and returns the modes there are then, as a console's.
func (m *msys) tell(what string) uint32 {
	fmt.Fprintln(m.ask, what)
	var signals, lines, echo int
	line, _ := m.answers.ReadString('\n')
	fmt.Sscan(line, &signals, &lines, &echo)
	return uint32(signals*windows.ENABLE_PROCESSED_INPUT | lines*windows.ENABLE_LINE_INPUT | echo*windows.ENABLE_ECHO_INPUT)
}

// programName is the name of a program, by its path.
func programName(path string) string {
	name := filepath.Base(path)
	if ext := filepath.Ext(name); strings.EqualFold(ext, ".exe") {
		name = name[:len(name)-len(ext)]
	}
	return name
}

// reading reports whether any of the processes waits to read a console: whether one
// of its threads is in the system call for that, and stays there: others made by it
// are short.
func reading(pids []uint32) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	t := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err := windows.Thread32First(snap, &t); err == nil; err = windows.Thread32Next(snap, &t) {
		if t.OwnerProcessID != uint32(os.Getpid()) && slices.Contains(pids, t.OwnerProcessID) && threadReads(t.ThreadID) {
			time.Sleep(2 * time.Millisecond)
			if threadReads(t.ThreadID) {
				return true
			}
		}
	}
	return false
}

func threadReads(id uint32) bool {
	thread, err := windows.OpenThread(windows.THREAD_QUERY_INFORMATION|windows.THREAD_GET_CONTEXT, false, id)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(thread)
	var last struct { // THREAD_LAST_SYSCALL_INFORMATION
		firstArgument uintptr
		number        uint16
		waited        uint64
	}
	const threadLastSystemCall = 21
	status, _, _ := ntQueryInformationThread.Call(uintptr(thread), threadLastSystemCall, uintptr(unsafe.Pointer(&last)), unsafe.Sizeof(last), 0)
	const ntDeviceIoControlFile = 7 // by which a console is asked for anything
	return status == 0 && last.number == ntDeviceIoControlFile
}
