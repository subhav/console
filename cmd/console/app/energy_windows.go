//go:build !nowails

package app

import (
	"log"
	"sync"
	"sync/atomic"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// batterySaver and energySaver are whether each is on, as Windows last said. Energy
// saver took battery saver's place in Windows 11 24H2, and has a signal of its own.
// Under either, Windows draws plain gray in place of Mica.
var batterySaver, energySaver atomic.Bool

// watchingEnergy has the app register for them only once.
var watchingEnergy sync.Once

// watchEnergy has Windows say whether either is on, now and whenever that changes,
// and tells the pages. The GUIDs are GUID_POWER_SAVING_STATUS and
// GUID_ENERGY_SAVER_STATUS. (The second does look like a placeholder, but it's
// Microsoft's: https://learn.microsoft.com/windows/win32/power/power-setting-guids)
func watchEnergy() {
	watchPowerSetting("battery saver", "{E00958C0-C213-4ACE-AC77-FECCED2EEEA5}", &batterySaver)
	watchPowerSetting("energy saver", "{550E8400-E29B-41D4-A716-446655440000}", &energySaver)
}

// watchPowerSetting keeps on up to date with one of Windows' power settings, which
// is a number: 0 for off.
func watchPowerSetting(name, guid string, on *atomic.Bool) {
	id, err := win.GUIDFromString(guid)
	if err != nil {
		log.Printf("%s: %v", name, err)
		return
	}
	// From the Windows SDK: DEVICE_NOTIFY_CALLBACK, POWERBROADCAST_SETTING and
	// DEVICE_NOTIFY_SUBSCRIBE_PARAMETERS.
	const notifyCallback = 2
	type powerSetting struct {
		guid   win.GUID
		length uint32
		value  uint32
	}
	type subscription struct{ callback, context uintptr }

	changed := func(context, event uintptr, setting *powerSetting) uintptr {
		log.Printf("Windows says %s is %d", name, setting.value)
		if now := setting.value != 0; on.Swap(now) != now {
			go tellFrames()
		}
		return 0
	}
	to := subscription{callback: win.NewCallback(changed)}
	var registration win.Handle // kept by Windows until the app exits
	register := win.NewLazySystemDLL("powrprof.dll").NewProc("PowerSettingRegisterNotification")
	if code, _, _ := register.Call(uintptr(unsafe.Pointer(&id)), notifyCallback, uintptr(unsafe.Pointer(&to)), uintptr(unsafe.Pointer(&registration))); code != 0 {
		log.Printf("not watching %s: %v", name, win.Errno(code))
	}
}
