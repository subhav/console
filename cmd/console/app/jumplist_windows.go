package app

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// The taskbar's menu for the app, its jump list, has a row for each shortcut, which
// launches the app with it: Windows keeps the list, so it's there with the app
// closed too. The rows are what Windows calls tasks: those in a list
// of our own naming go if the user turns off recent items, and can be
// removed one by one, which we'd have to heed.
//
// It's made with COM, whose objects are called by their methods' places in a
// table, as shobjidl_core.h and propsys.h have them.

var coCreateInstance = win.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

func guid(s string) *win.GUID {
	id, err := win.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return &id
}

var (
	classDestinationList  = guid("{77f10cf0-3db5-4966-b520-b7c54fd35ed6}")
	classObjectCollection = guid("{2d3468c1-36a7-43b6-ac24-d3f02fd9607a}")
	classShellLink        = guid("{00021401-0000-0000-c000-000000000046}")

	idDestinationList  = guid("{6332debf-87b5-4670-90c0-5e57b408a49e}") // ICustomDestinationList
	idObjectCollection = guid("{5632b1a4-e38a-400a-928a-d4cd63230295}") // IObjectCollection
	idObjectArray      = guid("{92ca9dcd-5622-4bba-a805-5e9f541bd8c9}") // IObjectArray
	idShellLink        = guid("{000214f9-0000-0000-c000-000000000046}") // IShellLinkW
	idPropertyStore    = guid("{886d8eeb-8cf2-4446-8d02-cdba1dbdcf99}") // IPropertyStore
)

// Methods, by their places.
const (
	queryInterface = 0
	release        = 2

	listBegin    = 4
	listAddTasks = 7
	listCommit   = 8

	collectionAdd = 5

	linkSetArguments    = 11
	linkSetIconLocation = 17
	linkSetPath         = 20

	storeSetValue = 6
	storeCommit   = 7
)

// comObject is any of COM's objects.
type comObject struct {
	methods *[32]uintptr
}

func newObject(class, id *win.GUID) (*comObject, error) {
	const inProcess = 1 // CLSCTX_INPROC_SERVER
	var o *comObject
	r, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(class)), 0, inProcess, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&o)))
	return o, failure(r)
}

func (o *comObject) call(method int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.methods[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return failure(r)
}

// as is the object by another of its interfaces.
func (o *comObject) as(id *win.GUID) (*comObject, error) {
	var other *comObject
	err := o.call(queryInterface, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&other)))
	return other, err
}

func (o *comObject) release() { o.call(release) }

func failure(hresult uintptr) error {
	if int32(hresult) < 0 {
		return syscall.Errno(uint32(hresult))
	}
	return nil
}

// offerShortcuts has the menu offer these, and no others.
func offerShortcuts(names []string) error {
	runtime.LockOSThread() // which COM is started for
	defer runtime.UnlockOSThread()
	if err := win.CoInitializeEx(0, win.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(win.S_FALSE) {
		return err
	}
	defer win.CoUninitialize()

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	list, err := newObject(classDestinationList, idDestinationList)
	if err != nil {
		return err
	}
	defer list.release()
	var slots uint32
	var removed *comObject // those the user has removed: tasks can't be
	if err := list.call(listBegin, uintptr(unsafe.Pointer(&slots)), uintptr(unsafe.Pointer(idObjectArray)), uintptr(unsafe.Pointer(&removed))); err != nil {
		return err
	}
	if removed != nil {
		removed.release()
	}
	if len(names) > 0 {
		if err := addTasks(list, exe, names); err != nil {
			return err
		}
	}
	return list.call(listCommit)
}

func addTasks(list *comObject, exe string, names []string) error {
	tasks, err := newObject(classObjectCollection, idObjectCollection)
	if err != nil {
		return err
	}
	defer tasks.release()
	for _, name := range names {
		link, err := launchLink(exe, "-shortcut="+name, name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		err = tasks.call(collectionAdd, uintptr(unsafe.Pointer(link)))
		link.release()
		if err != nil {
			return err
		}
	}
	array, err := tasks.as(idObjectArray)
	if err != nil {
		return err
	}
	defer array.release()
	return list.call(listAddTasks, uintptr(unsafe.Pointer(array)))
}

// launchLink is a link that launches exe with an argument, and is called title.
func launchLink(exe, arg, title string) (*comObject, error) {
	link, err := newObject(classShellLink, idShellLink)
	if err != nil {
		return nil, err
	}
	err = fillLink(link, exe, syscall.EscapeArg(arg), title)
	if err != nil {
		link.release()
		return nil, err
	}
	return link, nil
}

func fillLink(link *comObject, exe, args, title string) error {
	path, err := win.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	line, err := win.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	if err := link.call(linkSetPath, uintptr(unsafe.Pointer(path))); err != nil {
		return err
	}
	if err := link.call(linkSetArguments, uintptr(unsafe.Pointer(line))); err != nil {
		return err
	}
	if err := link.call(linkSetIconLocation, uintptr(unsafe.Pointer(path)), 0); err != nil {
		return err
	}
	return setTitle(link, title)
}

// setTitle says what a link is called: the menu goes by this property of it
// alone, and has no row without it.
func setTitle(link *comObject, title string) error {
	// PKEY_Title.
	key := struct {
		format win.GUID
		id     uint32
	}{*guid("{f29f85e0-4ff9-1068-ab91-08002b27b3d9}"), 2}
	text, err := win.UTF16PtrFromString(title)
	if err != nil {
		return err
	}
	// A PROPVARIANT.
	const isWideString = 31 // VT_LPWSTR
	value := struct {
		kind uint16
		_    [3]uint16
		text *uint16
		_    uintptr
	}{kind: isWideString, text: text}
	store, err := link.as(idPropertyStore)
	if err != nil {
		return err
	}
	defer store.release()
	if err := store.call(storeSetValue, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))); err != nil {
		return err
	}
	return store.call(storeCommit)
}
