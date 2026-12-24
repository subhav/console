package app

import (
	"strconv"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// gtk3Look is whether the desktop's apps look as GTK 3's do, which was GNOME's
// look till libadwaita's, and is still what apps have elsewhere: see
// web/static/platform/gtk3.css.
var gtk3Look = sync.OnceValue(func() bool { return !hasLibadwaita(shellVersion()) })

// hasLibadwaita is whether the apps of a GNOME of this version have
// libadwaita's look: since 43, when Files did.
func hasLibadwaita(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n >= 43
}

// shellVersion is GNOME's version, "42.9", as its shell says; or "", if the
// desktop isn't GNOME.
func shellVersion() (version string) {
	bus, err := dbus.SessionBus()
	if err != nil {
		return ""
	}
	bus.Object("org.gnome.Shell", "/org/gnome/Shell").
		Call("org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, "org.gnome.Shell", "ShellVersion").Store(&version)
	return version
}
