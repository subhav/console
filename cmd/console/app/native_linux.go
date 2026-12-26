//go:build purego && !nowails

package app

import (
	"net/url"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func platformApp(*application.Options, url.Values) {}

// platformHandOff has nothing to do.
func platformHandOff() {}

// platformWindow leaves the window hidden, till its page is there.
func platformWindow(opts *application.WebviewWindowOptions) {
	opts.Hidden = true
}

// platformShow has the page draw the window's title bar, as GNOME's apps do
// theirs, and shows it. Wails' own Frameless leaves a bare rectangle; this
// is what an AdwWindow is: a window with a title bar of its own, which it
// never shows. So GTK still draws its shadow and rounded corners, and its
// edges size it; and libadwaita, if the desktop's apps have it, styles them.
func platformShow(window application.Window) {
	var once sync.Once
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { once.Do(func() { show(window) }) })
}

func show(window application.Window) {
	application.InvokeSync(func() {
		w := uintptr(window.NativeWindow())
		if w == 0 {
			return // gone already
		}
		styleWindows()
		titlebar := gtk.boxNew(0, 0)
		gtk.setVisible(titlebar, false)
		gtk.setTitlebar(w, titlebar)
		gtk.setOverflow(w, gtkOverflowHidden) // the page's corners, too
		gtk.signalConnect(w, "state-flags-changed", stateChanged, uintptr(window.ID()), 0, 0)
	})
	window.Show()
}

// styleWindows has libadwaita style GTK's part of the windows, if the desktop's
// apps have it. Otherwise that's GTK 4's own, but for what the desktop's apps,
// of GTK 3, have otherwise (gtk3CSS).
var styleWindows = sync.OnceFunc(func() {
	for _, setting := range []string{"gtk-decoration-layout", "gtk-cursor-blink"} {
		gtk.signalConnect(gtk.settingsDefault(), "notify::"+setting, settingChanged, 0, 0, 0)
	}
	if !gtk3Look() {
		if gtk.adwInit != nil {
			gtk.adwInit()
			gtk.signalConnect(gtk.adwStyle(), "notify::high-contrast", settingChanged, 0, 0, 0)
		}
		return
	}
	css := gtk.cssProviderNew()
	gtk.cssProviderLoad(css, gtk3CSS, -1)
	gtk.addProviderForDisplay(gtk.displayGetDefault(), css, gtkPriorityApp)
	gtk.objectUnref(css)
})

// gtk3CSS has the lower corners round, as GNOME's own apps had them by then;
// and menus of the window's color, not the white of a field, which is for the
// item pointed at (in the dark, a lighter gray).
const gtk3CSS = `
window.csd:not(.maximized):not(.fullscreen):not(.tiled) { border-radius: 8px; }
popover.menu > contents, popover.menu > arrow { background-color: @theme_bg_color; }
popover.menu modelbutton:hover, popover.menu modelbutton:selected { background-color: shade(@theme_bg_color, 1.25); }
`

// platformMenu is for a Mac's menu bar: a window's menu is in it, here.
func platformMenu(*application.App) {}

// platformFrame is how the user has their desktop: the font for code;
// and as GTK says it,
//   - the title bar's buttons, "icon:minimize,maximize,close", those before the
//     colon at the left;
//   - whether they need more contrast, which a GTK 3 theme has itself;
//   - whether a cursor is steady, and doesn't blink;
//   - whether the window is the active one, as other apps' windows look.
func platformFrame(window application.Window) map[string]any {
	state := map[string]any{"mono": monoFont()}
	application.InvokeSync(func() {
		w := uintptr(window.NativeWindow())
		if w == 0 {
			return
		}
		state["buttons"] = settingString("gtk-decoration-layout")
		state["contrast"] = !gtk3Look() && gtk.adwInit != nil && gtk.adwHighContrast(gtk.adwStyle())
		state["steady"] = !settingBool("gtk-cursor-blink")
		state["active"] = gtk.getStateFlags(w)&gtkBackdrop == 0
	})
	return state
}

// settingString is one of GTK's settings: on GTK's thread, as settingBool.
func settingString(name string) string {
	var v gvalue
	gtk.valueInit(&v, gtypeString)
	defer gtk.valueUnset(&v)
	gtk.objectGetProperty(gtk.settingsDefault(), name, &v)
	return gtk.valueGetString(&v)
}

func settingBool(name string) bool {
	var v gvalue
	gtk.valueInit(&v, gtypeBool)
	gtk.objectGetProperty(gtk.settingsDefault(), name, &v)
	return int32(v.data[0]) != 0
}

// What GTK calls, on its thread. There can only be so many of these, ever,
// so they're not made for each menu.
var (
	stateChanged = purego.NewCallback(func(widget, before, window uintptr) uintptr {
		if (uint32(before)^gtk.getStateFlags(widget))&gtkBackdrop != 0 {
			if w, ok := application.Get().Window.GetByID(uint(window)); ok {
				go tellFrame(w)
			}
		}
		return 0
	})
	settingChanged = purego.NewCallback(func(settings, property, _ uintptr) uintptr {
		go tellFrames()
		return 0
	})
)

func tellFrames() {
	for _, w := range application.Get().Window.GetAll() {
		tellFrame(w)
	}
}

// The page moves the window itself (web/src/title-bar.js), with Wails' own message.
func platformDrag(application.Window) {}
