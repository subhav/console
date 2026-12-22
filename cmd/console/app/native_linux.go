//go:build purego

package app

import (
	"errors"
	"net/url"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// gtk is what this asks of GTK itself: what Wails doesn't.
var gtk struct {
	boxNew            func(orientation, spacing int32) uintptr
	setVisible        func(widget uintptr, visible bool)
	setOverflow       func(widget uintptr, overflow int32)
	setTitlebar       func(window, titlebar uintptr)
	settingsDefault   func() uintptr
	objectGetProperty func(object uintptr, name string, value *gvalue)
	valueInit         func(value *gvalue, gtype uintptr) *gvalue
	valueGetString    func(value *gvalue) string
	valueUnset        func(value *gvalue)
	adwInit           func() // nil without libadwaita
}

// gvalue is a GValue.
type gvalue struct {
	gtype uintptr
	data  [2]uint64
}

const (
	gtypeString       = 16 << 2 // G_TYPE_STRING
	gtkOverflowHidden = 1
)

// noWebView is why there's no WebKitGTK to show a page in, if there's none.
// It finds the functions of gtk.
var noWebView = sync.OnceValue(func() error {
	if _, err := purego.Dlopen("libwebkitgtk-6.0.so.4", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
		return errors.New("no WebKitGTK 6.0")
	}
	lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return errors.New("no GTK 4")
	}
	// A library's symbols include those of the ones it needs: GObject's.
	for name, f := range map[string]any{
		"gtk_box_new":              &gtk.boxNew,
		"gtk_widget_set_visible":   &gtk.setVisible,
		"gtk_widget_set_overflow":  &gtk.setOverflow,
		"gtk_window_set_titlebar":  &gtk.setTitlebar,
		"gtk_settings_get_default": &gtk.settingsDefault,
		"g_object_get_property":    &gtk.objectGetProperty,
		"g_value_init":             &gtk.valueInit,
		"g_value_get_string":       &gtk.valueGetString,
		"g_value_unset":            &gtk.valueUnset,
	} {
		symbol, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(f, symbol)
	}
	if adw, err := purego.Dlopen("libadwaita-1.so.0", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err == nil {
		purego.RegisterLibFunc(&gtk.adwInit, adw, "adw_init")
	}
	return nil
})

func platformApp(*application.Options, url.Values) {}

// platformWindow leaves the window hidden, till its page is there.
func platformWindow(opts *application.WebviewWindowOptions) {
	opts.Hidden = true
}

// platformShow has the page draw the window's title bar, as GNOME's apps do
// theirs, and shows it. Wails' own Frameless leaves a bare rectangle; this
// is what an AdwWindow is: a window with a title bar of its own, which it
// never shows. So GTK still draws its shadow and rounded corners, and its
// edges size it; and libadwaita, if it's here, styles them.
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
		if gtk.adwInit != nil {
			gtk.adwInit()
		}
		titlebar := gtk.boxNew(0, 0)
		gtk.setVisible(titlebar, false)
		gtk.setTitlebar(w, titlebar)
		gtk.setOverflow(w, gtkOverflowHidden) // the page's corners, too
	})
	window.Show()
}

// platformMenu is for a Mac's menu bar: a window's menu is in it, here.
func platformMenu(*application.App) {}

// platformButtons is which of the title bar's buttons the user has, and where, as
// GTK says it: "icon:minimize,maximize,close", those before the colon at the
// left.
func platformButtons() (layout string) {
	application.InvokeSync(func() {
		settings := gtk.settingsDefault()
		if settings == 0 {
			return
		}
		var v gvalue
		gtk.valueInit(&v, gtypeString)
		gtk.objectGetProperty(settings, "gtk-decoration-layout", &v)
		layout = gtk.valueGetString(&v)
		gtk.valueUnset(&v)
	})
	return layout
}
