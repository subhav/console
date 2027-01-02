package conpty

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/raggedy/console/internal/wincon"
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
		follower: follower{Cursor: wincon.NewCursor(cols, rows)}}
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
	c.follower.Resize(cols, rows)
	c.mu.Unlock()
	return c.call("ConptyResizePseudoConsole", uintptr(c.handle), size(cols, rows))
}

// Read reads what programs write to it, as lines: see follower.
func (c *Console) Read(p []byte) (int, error) {
	for len(c.unread) == 0 {
		n, err := c.out.Read(c.buf)
		if n > 0 {
			c.mu.Lock()
			if os.Getenv("CONHOST_TRACE") != "" {
				fmt.Fprintf(os.Stderr, "TRACE %p raw %q\n", c, c.buf[:n])
			}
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
	if os.Getenv("CONHOST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "TRACE %p lines %q\n", c, text)
	}
	c.follower.Expect(text)
	c.mu.Unlock()
	_, err := c.Write([]byte(text))
	return err
}

// Forget is for lines that no program read, and none will.
func (c *Console) Forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.follower.Forget()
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
	handles := make([]windows.Handle, len(files))
	for i, f := range files {
		handles[i] = windows.Handle(f.Fd())
	}
	// This attribute's value is the handle itself, not where it is.
	in := wincon.Attribute{Name: windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, Value: *(*unsafe.Pointer)(unsafe.Pointer(&c.handle)), Size: unsafe.Sizeof(c.handle)}
	return wincon.Start(&exec.Cmd{Path: path, Args: args, Env: env, Dir: dir}, in, [3]windows.Handle{}, handles...)
}
