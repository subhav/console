package app

import (
	"fmt"
	"math"
	"sync"

	"github.com/godbus/dbus/v5"
)

// The desktop's settings, as its portal tells apps of them: GNOME's and
// KDE's both do.
const (
	portal        = "org.freedesktop.portal.Desktop"
	portalPath    = "/org/freedesktop/portal/desktop"
	portalSetting = "org.freedesktop.portal.Settings"
	appearance    = "org.freedesktop.appearance"
	accentKey     = "accent-color"
)

// sessionBus is a connection to the desktop's bus, if there is one:
// dbus.SessionBus would start one of its own otherwise, as over ssh -X, which
// nothing ends.
var sessionBus = sync.OnceValues(func() (*dbus.Conn, error) {
	bus, err := dbus.SessionBusPrivateNoAutoStartup()
	if err != nil {
		return nil, err
	}
	if err := bus.Auth(nil); err != nil {
		return nil, err
	}
	return bus, bus.Hello()
})

// accentColor is the accent color the user chose in their desktop, as CSS
// has it; or "", for the console's own.
func accentColor() string {
	v, err := desktopSetting(accentKey)
	if err != nil {
		return ""
	}
	return cssColor(v)
}

// desktopSetting is one of how the user has things look, if the desktop says.
func desktopSetting(key string) (v dbus.Variant, err error) {
	bus, err := sessionBus()
	if err != nil {
		return v, err
	}
	err = bus.Object(portal, portalPath).Call(portalSetting+".ReadOne", dbus.FlagNoAutoStart, appearance, key).Store(&v)
	return v, err
}

// watchAccent calls changed with each accent color the user chooses from now
// on.
func watchAccent(changed func(color string)) {
	bus, err := sessionBus()
	if err != nil {
		return
	}
	if err := bus.AddMatchSignal(dbus.WithMatchInterface(portalSetting), dbus.WithMatchMember("SettingChanged"), dbus.WithMatchArg(0, appearance)); err != nil {
		return
	}
	signals := make(chan *dbus.Signal, 8)
	bus.Signal(signals)
	for s := range signals {
		if s.Name != portalSetting+".SettingChanged" || len(s.Body) != 3 || s.Body[1] != accentKey {
			continue
		}
		if v, ok := s.Body[2].(dbus.Variant); ok {
			changed(cssColor(v))
		}
	}
}

// cssColor is a color as the portal has it: red, green and blue, from 0 to
// 1; or out of that, for none.
func cssColor(v dbus.Variant) string {
	var c struct{ R, G, B float64 }
	if err := v.Store(&c); err != nil {
		return ""
	}
	for _, x := range []float64{c.R, c.G, c.B} {
		if !(x >= 0 && x <= 1) {
			return ""
		}
	}
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(c.R*255)), int(math.Round(c.G*255)), int(math.Round(c.B*255)))
}
