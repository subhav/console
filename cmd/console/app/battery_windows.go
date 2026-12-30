//go:build !nowails

package app

import (
	"log"
	"sync"
	"sync/atomic"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// batterySaver is whether Windows' battery saver is on, as it last said. Windows
// then draws plain gray in place of Mica, and has no way to ask about that itself.
var batterySaver atomic.Bool

// watchingBattery has the app register for it only once.
var watchingBattery sync.Once

// watchBatterySaver has Windows say whether battery saver is on, now and whenever
// that changes, and tells the pages.
func watchBatterySaver() {
	// From the Windows SDK: GUID_POWER_SAVING_STATUS, DEVICE_NOTIFY_CALLBACK,
	// DEVICE_NOTIFY_SUBSCRIBE_PARAMETERS and POWERBROADCAST_SETTING.
	powerSavingStatus := win.GUID{Data1: 0xe00958c0, Data2: 0xc213, Data3: 0x4ace, Data4: [8]byte{0xac, 0x77, 0xfe, 0xcc, 0xed, 0x2e, 0xee, 0xa5}}
	const notifyCallback = 2
	type subscription struct{ callback, context uintptr }
	type powerSetting struct {
		guid   win.GUID
		length uint32
		value  uint32
	}

	changed := func(context, event uintptr, setting *powerSetting) uintptr {
		on := setting.value != 0
		if batterySaver.Swap(on) != on {
			go tellFrames()
		}
		return 0
	}
	to := subscription{callback: win.NewCallback(changed)}
	var registration win.Handle // kept by Windows until the app exits
	register := win.NewLazySystemDLL("powrprof.dll").NewProc("PowerSettingRegisterNotification")
	if code, _, _ := register.Call(uintptr(unsafe.Pointer(&powerSavingStatus)), notifyCallback, uintptr(unsafe.Pointer(&to)), uintptr(unsafe.Pointer(&registration))); code != 0 {
		log.Printf("not watching battery saver: %v", win.Errno(code))
	}
}
