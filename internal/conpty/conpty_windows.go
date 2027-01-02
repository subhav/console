package conpty

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Dir is the folder with conpty.dll and OpenConsole.exe, which go generate
// gets: by default, the program's own.
var Dir = func() string {
	exe, _ := os.Executable()
	return filepath.Dir(exe)
}()

// A Console is one that we're the terminal of: what's read from it is its
// output, and what's written to it is typed.
type Console struct {
	library *windows.DLL
	handle  windows.Handle
	in, out *os.File
	end     sync.Once
	typing  sync.Mutex // held to write

	mu       sync.Mutex // guards the rest
	follower follower
	buf      []byte
	unread   []byte // of its output, what follow gave
}

// OpenConsole makes a console, with nothing in it.
func OpenConsole(cols, rows uint16) (*Console, error) {
	library, err := windows.LoadDLL(filepath.Join(Dir, "conpty.dll"))
	if err != nil {
		return nil, fmt.Errorf("no conpty.dll beside the console: %w", err)
	}
	inR, in, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	out, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		in.Close()
		return nil, err
	}
	// The console has its own copies of these.
	defer inR.Close()
	defer outW.Close()
	c := &Console{library: library, in: in, out: out, buf: make([]byte, 32*1024),
		follower: follower{cols: int(cols), rows: int(rows), row: 1, col: 1}}
	err = c.call("ConptyCreatePseudoConsole", size(cols, rows), inR.Fd(), outW.Fd(), 0, uintptr(unsafe.Pointer(&c.handle)))
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// call calls a function of the library's, which returns an HRESULT.
func (c *Console) call(name string, args ...uintptr) error {
	proc, err := c.library.FindProc(name)
	if err != nil {
		return err
	}
	if hr, _, _ := proc.Call(args...); int32(hr) < 0 {
		return fmt.Errorf("%s: %#x", name, uint32(hr))
	}
	return nil
}

// size is a COORD, as an argument.
func size(cols, rows uint16) uintptr { return uintptr(uint32(cols) | uint32(rows)<<16) }

// Resize sets its size.
func (c *Console) Resize(cols, rows uint16) error {
	c.mu.Lock()
	f := &c.follower
	f.cols, f.rows = int(cols), int(rows)
	f.row, f.col = min(f.row, f.rows), min(f.col, f.cols)
	c.mu.Unlock()
	return c.call("ConptyResizePseudoConsole", uintptr(c.handle), size(cols, rows))
}

// Read reads what programs write to it, as lines: see follower.
func (c *Console) Read(p []byte) (int, error) {
	for len(c.unread) == 0 {
		n, err := c.out.Read(c.buf)
		if n > 0 {
			c.mu.Lock()
			out, answer := c.follower.follow(c.buf[:n])
			c.mu.Unlock()
			c.unread = out
			if answer != "" {
				c.Write([]byte(answer))
			}
		}
		if err != nil && len(c.unread) == 0 {
			return 0, err
		}
	}
	n := copy(p, c.unread)
	c.unread = c.unread[n:]
	return n, nil
}

// Write types to it, as a terminal sends keys.
func (c *Console) Write(p []byte) (int, error) {
	c.typing.Lock()
	defer c.typing.Unlock()
	return c.in.Write(p)
}

// TypeLines types to a program that reads lines, each ended by a carriage return,
// and leaves out of the output what the console then shows of them.
func (c *Console) TypeLines(text string) error {
	c.mu.Lock()
	c.follower.expect(string(echoOf([]byte(text))))
	c.mu.Unlock()
	_, err := c.Write([]byte(text))
	return err
}

// Forget is for lines that no program read, and none will.
func (c *Console) Forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.follower.forget()
}

// End ends what runs in it, as closing a console's window does, and then its
// output.
func (c *Console) End() {
	c.end.Do(func() {
		if c.handle != 0 {
			go c.call("ConptyClosePseudoConsole", uintptr(c.handle)) // which may wait for them
		}
	})
}

// Close ends it, and lets go of it.
func (c *Console) Close() error {
	c.End()
	return errors.Join(c.in.Close(), c.out.Close())
}

// Start starts a program in it, by its path, and the arguments that it's told of,
// its name among them. Its standard handles are none: it may open the console
// (CONIN$ and CONOUT$). It inherits the files given, by the same handles.
func (c *Console) Start(path string, args, env []string, dir string, files ...*os.File) (*os.Process, error) {
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	// This attribute's value is the handle itself, not where it is.
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&c.handle)), unsafe.Sizeof(c.handle)); err != nil {
		return nil, err
	}
	handles := make([]windows.Handle, len(files))
	for i, f := range files {
		handles[i] = windows.Handle(f.Fd())
		if err := windows.SetHandleInformation(handles[i], windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return nil, err
		}
	}
	if len(handles) > 0 {
		if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0])); err != nil {
			return nil, err
		}
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES // or it would have ours
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return nil, err
	}
	var in *uint16
	if dir != "" {
		if in, err = windows.UTF16PtrFromString(dir); err != nil {
			return nil, err
		}
	}
	block, err := environment(env)
	if err != nil {
		return nil, err
	}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(name, line, nil, nil, len(handles) > 0, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, &block[0], in, &si.StartupInfo, &pi)
	if err != nil {
		return nil, &os.PathError{Op: "start", Path: path, Err: err}
	}
	windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process) // which keeps the id its own, until it's found
	return os.FindProcess(int(pi.ProcessId))
}

// environment is env as a process is given it: each variable ended by a zero, and
// another at the end, the last of a name that's there twice, whatever its case.
func environment(env []string) ([]uint16, error) {
	var block []uint16
	seen := map[string]bool{}
	for _, kv := range slices.Backward(env) {
		name, _, ok := strings.Cut(kv[min(1, len(kv)):], "=") // as =C:=C:\folder may be one
		if name = strings.ToUpper(kv[:min(1, len(kv))] + name); !ok || seen[name] {
			continue
		}
		if strings.ContainsRune(kv, 0) {
			return nil, fmt.Errorf("a variable with a NUL: %q", name)
		}
		seen[name] = true
		block = append(append(block, utf16.Encode([]rune(kv))...), 0)
	}
	if len(block) == 0 {
		block = append(block, 0)
	}
	return append(block, 0), nil
}
