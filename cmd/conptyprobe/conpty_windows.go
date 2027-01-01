package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// api is a ConPTY: Windows' own, or the one in a conpty.dll.
type api struct {
	name                  string
	create, resize, close *windows.LazyProc
}

var builtIn = api{"Windows' own",
	windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole"),
	windows.NewLazySystemDLL("kernel32.dll").NewProc("ResizePseudoConsole"),
	windows.NewLazySystemDLL("kernel32.dll").NewProc("ClosePseudoConsole"),
}

// The package of the newer one, which Microsoft publishes for apps to ship.
const (
	packageVersion = "1.25.261218001"
	packageURL     = "https://api.nuget.org/v3-flatcontainer/microsoft.windows.console.conpty/" + packageVersion + "/microsoft.windows.console.conpty." + packageVersion + ".nupkg"
	packageSum     = "86e2d70f26646b6d717471d31d3c66651de9c2d96fd3e893a798e1682c9054ed"
)

// shipped downloads the newer ConPTY to dir.
func shipped(dir string) (api, error) {
	res, err := http.Get(packageURL)
	if err != nil {
		return api{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return api{}, err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != packageSum {
		return api{}, errors.New("the package isn't the one expected")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return api{}, err
	}
	for name, in := range map[string]string{
		"conpty.dll":      "runtimes/win-x64/native/conpty.dll",
		"OpenConsole.exe": "build/native/runtimes/x64/OpenConsole.exe",
	} {
		f, err := z.Open(in)
		if err != nil {
			return api{}, err
		}
		b, err := io.ReadAll(f)
		if err != nil {
			return api{}, err
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
			return api{}, err
		}
	}
	dll := windows.NewLazyDLL(filepath.Join(dir, "conpty.dll"))
	a := api{"the one of " + packageVersion,
		dll.NewProc("ConptyCreatePseudoConsole"), dll.NewProc("ConptyResizePseudoConsole"), dll.NewProc("ConptyClosePseudoConsole")}
	return a, a.create.Find()
}

// terminal is a ConPTY, and our ends of it.
type terminal struct {
	api
	h       windows.Handle
	in, out *os.File
}

func (a api) open(cols, rows int16) (*terminal, error) {
	var inR, inW, outR, outW windows.Handle
	if err := errors.Join(windows.CreatePipe(&inR, &inW, nil, 0), windows.CreatePipe(&outR, &outW, nil, 0)); err != nil {
		return nil, err
	}
	t := &terminal{api: a, in: os.NewFile(uintptr(inW), "in"), out: os.NewFile(uintptr(outR), "out")}
	hr, _, _ := a.create.Call(size(cols, rows), uintptr(inR), uintptr(outW), 0, uintptr(unsafe.Pointer(&t.h)))
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	if hr != 0 {
		return nil, fmt.Errorf("CreatePseudoConsole: %#x", hr)
	}
	return t, nil
}

func size(cols, rows int16) uintptr { return uintptr(uint32(uint16(cols)) | uint32(uint16(rows))<<16) }

func (t *terminal) setSize(cols, rows int16) { t.resize.Call(uintptr(t.h), size(cols, rows)) }

// start starts a program in the terminal. Its standard handles are none, and
// not ours, which it would get if ours aren't a console's: it's to open CONIN$
// and CONOUT$ itself.
func (t *terminal) start(args ...string) (windows.Handle, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, err
	}
	defer attrs.Delete()
	// The attribute's value is the handle itself, not where it is.
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&t.h)), unsafe.Sizeof(t.h)); err != nil {
		return 0, err
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return 0, err
	}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(nil, line, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, nil, &si.StartupInfo, &pi)
	if err != nil {
		return 0, err
	}
	windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

// pipe makes a named pipe, for one to open the other end of: to read from, or to
// write to.
func pipe(name string, theyRead bool) (path string, ours *os.File, err error) {
	path = `\\.\pipe\` + name
	access := uint32(windows.PIPE_ACCESS_INBOUND)
	if theyRead {
		access = windows.PIPE_ACCESS_OUTBOUND
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", nil, err
	}
	h, err := windows.CreateNamedPipe(p, access, windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 65536, 65536, 0, nil)
	if err != nil {
		return "", nil, err
	}
	return path, os.NewFile(uintptr(h), path), nil
}
