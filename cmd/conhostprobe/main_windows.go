// Conhostprobe is an experiment: a console of Windows' that we're the host of, in
// place of Windows' own (conhost.exe) or the one that ConPTY starts. It runs some
// programs in it, and logs each thing that they ask of their console.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A try is a program to run, and what to type to it, each time that it reads.
type try struct {
	name string
	args []string
	keys []string // "^C" is an event, not a key
}

const (
	gitBash    = `C:\Program Files\Git\bin\bash.exe`
	powershell = `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`
	pwsh       = `C:\Program Files\PowerShell\7\pwsh.exe`
)

var tries = []try{
	{"cmd-echo", []string{"cmd", "/c", "echo hi"}, nil},
	{"cmd-stderr", []string{"cmd", "/c", "echo out& echo err>&2"}, nil},
	{"cmd-child", []string{"cmd", "/c", "python -c \"import sys; print('out', flush=True); print('err', file=sys.stderr)\""}, nil},
	{"cmd-prompt", []string{"cmd", "/q", "/k", "echo ready"}, []string{"echo typed\r", "set /p x=ask:\r", "answer\r", "pause\r", " ", "exit\r"}},
	{"python-input", []string{"python", "-c", "print('got', input('name: '))"}, []string{"me\r"}},
	{"python-getpass", []string{"python", "-c", "import getpass; print('got', getpass.getpass())"}, []string{"secret\r"}},
	{"python-keyboard", []string{"python", "-c", "import msvcrt; print('got', msvcrt.getwch())"}, []string{"k"}},
	{"choice", []string{"choice", "/m", "sure"}, []string{"y"}},
	{"timeout", []string{"timeout", "/t", "20"}, []string{" "}},
	{"powershell-echo", []string{powershell, "-NoProfile", "-Command", "Write-Output out; Write-Error err; cmd /c 'echo child& echo childerr>&2'"}, nil},
	{"powershell-read", []string{powershell, "-NoProfile", "-Command", "$a = Read-Host name; $b = Read-Host -AsSecureString pass; $c = [Console]::ReadKey($true); \"$a $($b.Length) $($c.Key)\""}, []string{"me\r", "secret\r", "k"}},
	{"powershell-prompt", []string{powershell, "-NoProfile", "-NoLogo"}, []string{"echo typed\r", "cmd /c pause\r", " ", "exit\r"}},
	{"pwsh-read", []string{pwsh, "-NoProfile", "-Command", "$a = Read-Host name; $b = Read-Host -AsSecureString pass; cmd /c 'echo childerr>&2'; \"$a $($b.Length)\""}, []string{"me\r", "secret\r"}},
	{"pwsh-prompt", []string{pwsh, "-NoProfile", "-NoLogo"}, []string{"echo typed\r", "exit\r"}},
	{"bash-echo", []string{gitBash, "-c", "echo out; echo err >&2; ls /nowhere; cmd //c 'echo child& echo childerr>&2'"}, nil},
	{"bash-read", []string{gitBash, "-c", "read x; echo got $x; read -s y; echo got ${#y}; read -n1 z; echo got $z"}, []string{"me\r", "secret\r", "k"}},
	{"bash-prompt", []string{gitBash, "--norc", "-i"}, []string{"echo typed\r", "cat\r", "line\r", "^C", "exit\r"}},
	{"ctrl-c-ping", []string{"cmd", "/c", "ping -n 30 127.0.0.1 & echo after"}, []string{"^C"}},
	{"ctrl-c-python", []string{"python", "-c", "\ntry: input('name: ')\nexcept KeyboardInterrupt: print('interrupted')"}, []string{"^C"}},
	{"ctrl-c-powershell", []string{powershell, "-NoProfile", "-NoLogo"}, []string{"Start-Sleep 30\r", "^C", "echo after\r", "exit\r"}},
	{"ctrl-c-unannounced", []string{"cmd", "/c", "ping -n 30 127.0.0.1 & echo after"}, []string{"^C"}},
	{"ctrl-c-bash", []string{gitBash, "-c", "trap 'echo trapped' INT; sleep 20; echo after"}, []string{"^C"}},
	{"stderr-own", []string{"cmd", "/c", "(echo out& echo err>&2& python -c \"import sys; print('out2', flush=True); print('err2', file=sys.stderr)\") 2>CONOUT$"}, nil},
	{"git-log", []string{"git", "log", "-3", "--oneline"}, []string{"q"}},
}

func main() {
	// ^C may be ignored where we're run, and what we start would ignore it too.
	windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler").Call(0, 0)
	dir := os.Args[1]
	failed := false
	var all sync.WaitGroup
	some := make(chan bool, 4) // that run at once
	for _, t := range tries {
		if len(os.Args) > 2 && !slices.Contains(os.Args[2:], t.name) {
			continue
		}
		some <- true
		all.Go(func() {
			defer func() { <-some }()
			file, err := os.Create(filepath.Join(dir, t.name+".txt"))
			if err != nil {
				panic(err)
			}
			defer file.Close()
			fmt.Fprintf(file, "%q\n", t.args)
			how := run(t, file)
			fmt.Printf("%-20s %s\n", t.name, how)
			if !strings.HasPrefix(how, "exit") {
				failed = true
			}
		})
	}
	all.Wait()
	if failed {
		os.Exit(1)
	}
}

// run tries one.
func run(t try, log *os.File) string {
	h, err := newHost(log)
	if err != nil {
		return err.Error()
	}
	h.quiet = strings.HasSuffix(t.name, "unannounced")
	process, err := h.run(t.args)
	if err != nil {
		return "starting it: " + err.Error()
	}
	h.mu.Lock()
	h.printf("== started %d", process.Pid)
	h.mu.Unlock()
	windows.CloseHandle(h.reference)
	ended := make(chan string)
	go func() {
		state, err := process.Wait()
		ended <- fmt.Sprintf("%v %v", state, err)
	}()
	limit := time.After(15 * time.Second)
	how := ""
	for how == "" {
		// A program may wait for a key with no read for us to see.
		quiet := time.After(2 * time.Second)
		select {
		case how = <-ended:
		case <-limit:
			how = "it didn't end"
			process.Kill()
		case said, ok := <-h.waiting:
			if !ok {
				h.waiting = nil
			} else if len(t.keys) > 0 && said != "" {
				time.Sleep(150 * time.Millisecond)
				t.keys = h.press(t.keys)
			}
		case <-quiet:
			if len(t.keys) > 0 {
				h.mu.Lock()
				h.printf("== nothing reads")
				h.mu.Unlock()
				t.keys = h.press(t.keys)
			}
		}
	}
	h.mu.Lock()
	h.printf("== %s", how)
	fmt.Fprintf(log, "\ncalls: %v\n", h.counts)
	h.mu.Unlock()
	if h.waiting != nil {
		time.Sleep(200 * time.Millisecond)
	}
	return how
}

func (h *host) press(keys []string) []string {
	if keys[0] == "^C" {
		h.signal(windows.CTRL_C_EVENT, 0)
	} else {
		h.typeKeys(keys[0])
	}
	return keys[1:]
}

// run starts a program in the console. Its stdout and stderr are each opened, so
// that we can tell them apart.
func (h *host) run(args []string) (*os.Process, error) {
	path, err := exec.LookPath(args[0])
	if err != nil {
		return nil, err
	}
	var ends [3]windows.Handle
	for i, name := range []string{"stdin", "stdout", "stderr"} {
		h.mu.Lock()
		h.opening = name
		h.mu.Unlock()
		if ends[i], err = h.client([]string{`\Input`, `\Output`, `\Output`}[i], true); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		defer windows.CloseHandle(ends[i])
	}
	// The driver has one object for \Output, a program's own. See if one that's new can
	// be had from here.
	for _, name := range []string{`\CurrentOut`, `\ScreenBuffer`, `\Console`} {
		for where, parent := range map[string]windows.Handle{"server": h.server, "reference": h.reference, "stdout": ends[1]} {
			end, err := open(name, parent, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.SYNCHRONIZE, true, windows.FILE_SYNCHRONOUS_IO_NONALERT)
			h.mu.Lock()
			h.printf("== %s of the %s: %v", name, where, err)
			h.mu.Unlock()
			if err == nil && name == `\CurrentOut` {
				ends[2] = end
				break
			}
		}
	}
	h.mu.Lock()
	h.opening = ""
	h.mu.Unlock()
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	const consoleReference = 10 | 0x20000 // PROC_THREAD_ATTRIBUTE_CONSOLE_REFERENCE
	if err := attrs.Update(consoleReference, unsafe.Pointer(&h.reference), unsafe.Sizeof(h.reference)); err != nil {
		return nil, err
	}
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&ends[0]), unsafe.Sizeof(ends)); err != nil {
		return nil, err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = ends[0], ends[1], ends[2]
	// cmd has rules of its own for quotes.
	line := windows.ComposeCommandLine(args)
	if args[0] == "cmd" {
		line = strings.Join(args, " ")
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	command, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return nil, err
	}
	var info windows.ProcessInformation
	err = windows.CreateProcess(name, command, nil, nil, true, windows.EXTENDED_STARTUPINFO_PRESENT, nil, nil, &si.StartupInfo, &info)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(info.Process)
	defer windows.CloseHandle(info.Thread)
	return os.FindProcess(int(info.ProcessId))
}

// exeOf is the name of a process's program.
func exeOf(pid uint32) string {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "?"
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, 1000)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) != nil {
		return "?"
	}
	return filepath.Base(windows.UTF16ToString(buf[:n]))
}
