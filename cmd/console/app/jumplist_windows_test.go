package app

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	win "golang.org/x/sys/windows"
)

func TestOfferShortcuts(t *testing.T) {
	for _, names := range [][]string{{"src", `two "words"`}, nil} {
		err := offerShortcuts(names)
		if err == syscall.Errno(win.E_NOTIMPL) {
			t.Skip("this Windows, Wine perhaps, has no such lists")
		}
		if err != nil {
			t.Errorf("%q: %v", names, err)
		}
	}
}

func TestLaunchLink(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := win.CoInitializeEx(0, win.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(win.S_FALSE) {
		t.Fatal(err)
	}
	defer win.CoUninitialize()
	link, err := launchLink(`C:\Windows\notepad.exe`, "-shortcut=my logs", "my logs")
	if err != nil {
		t.Fatal(err)
	}
	defer link.release()
	const linkGetArguments = 10
	var args [100]uint16
	if err := link.call(linkGetArguments, uintptr(unsafe.Pointer(&args[0])), uintptr(len(args))); err != nil {
		t.Fatal(err)
	}
	if got := win.UTF16ToString(args[:]); got != `"-shortcut=my logs"` {
		t.Errorf("arguments %s", got)
	}
}
