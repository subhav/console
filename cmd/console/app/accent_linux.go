package app

import (
	"fmt"
	"math"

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

// accentColor is the accent color the user chose in their desktop, as CSS
// has it; or "", for the console's own.
func accentColor() string {
	v, err := desktopSetting(accentKey)
	if err != nil {
		return ""
	}
	return cssColor(v)
}

// highContrast is whether the user needs more contrast.
func highContrast() bool {
	v, err := desktopSetting("contrast")
	return err == nil && v.Value() == uint32(1)
}

// desktopSetting is one of how the user has things look, if the desktop says.
func desktopSetting(key string) (v dbus.Variant, err error) {
	bus, err := dbus.SessionBus()
	if err != nil {
		return v, err
	}
	err = bus.Object(portal, portalPath).Call(portalSetting+".ReadOne", dbus.FlagNoAutoStart, appearance, key).Store(&v)
	return v, err
}

// watchAccent calls changed with each accent color the user chooses from now
// on.
func watchAccent(changed func(color string)) {
	bus, err := dbus.SessionBus()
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
	return cssRGB(c.R, c.G, c.B)
}

func cssRGB(r, g, b float64) string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(r*255)), int(math.Round(g*255)), int(math.Round(b*255)))
}
