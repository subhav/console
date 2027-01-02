package wincon

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// An Attribute is what has a program start in a console of ours.
type Attribute struct {
	Name  uintptr
	Value unsafe.Pointer
	Size  uintptr
}

// Start starts cmd in a console, which package os/exec has no way to. Its stdin, stdout
// and stderr are std, whatever cmd says, or none where that's 0. It inherits those, and
// more, by the same handles.
func Start(cmd *exec.Cmd, console Attribute, std [3]windows.Handle, more ...windows.Handle) (*os.Process, error) {
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	if err := attrs.Update(console.Name, console.Value, console.Size); err != nil {
		return nil, err
	}
	var handles []windows.Handle
	for _, h := range append(std[:], more...) {
		if h == 0 || slices.Contains(handles, h) {
			continue
		}
		if err := windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return nil, err
		}
		handles = append(handles, h)
	}
	if len(handles) > 0 {
		if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0])); err != nil {
			return nil, err
		}
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES // or it would have ours
	si.StdInput, si.StdOutput, si.StdErr = std[0], std[1], std[2]
	name, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		return nil, err
	}
	var in *uint16
	if cmd.Dir != "" {
		if in, err = windows.UTF16PtrFromString(cmd.Dir); err != nil {
			return nil, err
		}
	}
	block, err := environment(cmd.Environ())
	if err != nil {
		return nil, err
	}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(name, line, nil, nil, len(handles) > 0, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, &block[0], in, &si.StartupInfo, &pi)
	if err != nil {
		return nil, &os.PathError{Op: "start", Path: cmd.Path, Err: err}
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
