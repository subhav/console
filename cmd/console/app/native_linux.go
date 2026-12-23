//go:build purego && !nowails

package app

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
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
	getStateFlags     func(widget uintptr) uint32
	setTitlebar       func(window, titlebar uintptr)
	settingsDefault   func() uintptr
	objectGetProperty func(object uintptr, name string, value *gvalue)
	valueInit         func(value *gvalue, gtype uintptr) *gvalue
	valueGetString    func(value *gvalue) string
	valueUnset        func(value *gvalue)
	adwInit           func() // nil without libadwaita

	getStyleContext       func(widget uintptr) uintptr
	styleLookupColor      func(context uintptr, name string, color *gdkRGBA) bool
	displayGetDefault     func() uintptr
	cssProviderNew        func() uintptr
	cssProviderLoad       func(provider uintptr, css string, length int)
	addProviderForDisplay func(display, provider uintptr, priority uint32)

	// For menus.
	windowGetChild       func(window uintptr) uintptr
	menuNew              func() uintptr
	menuAppendSection    func(menu, label, section uintptr)
	menuAppendItem       func(menu, item uintptr)
	menuItemNew          func(label, action string) uintptr
	menuItemSetAttribute func(item uintptr, name string, value uintptr)
	variantNewString     func(s string) uintptr
	variantGetString     func(v, length uintptr) string
	variantTypeNew       func(s string) uintptr
	simpleActionNew      func(name string, parameter uintptr) uintptr
	simpleActionStateful func(name string, parameter, state uintptr) uintptr
	simpleActionGroupNew func() uintptr
	actionMapAdd         func(group, action uintptr)
	insertActionGroup    func(widget uintptr, name string, group uintptr)
	popoverMenuNew       func(menu uintptr) uintptr
	popoverSetPointingTo func(popover uintptr, rect *gdkRectangle)
	popoverSetHasArrow   func(popover uintptr, has bool)
	popoverPopup         func(popover uintptr)
	widgetSetHalign      func(widget uintptr, align int32)
	widgetSetParent      func(widget, parent uintptr)
	widgetUnparent       func(widget uintptr)
	signalConnect        func(object uintptr, signal string, callback, data, destroy uintptr, flags int32) uint64
	idleAdd              func(callback, data uintptr) uint32
	objectUnref          func(object uintptr)
}

// gvalue is a GValue.
type gvalue struct {
	gtype uintptr
	data  [2]uint64
}

type gdkRGBA struct{ red, green, blue, alpha float32 }

type gdkRectangle struct{ x, y, width, height int32 }

const (
	gtypeString       = 16 << 2 // G_TYPE_STRING
	gtkAlignStart     = 1
	gtkOverflowHidden = 1
	gtkBackdrop       = 1 << 6
	gtkPriorityApp    = 600 // GTK_STYLE_PROVIDER_PRIORITY_APPLICATION: over the theme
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
		"gtk_box_new":                &gtk.boxNew,
		"gtk_widget_set_visible":     &gtk.setVisible,
		"gtk_widget_set_overflow":    &gtk.setOverflow,
		"gtk_widget_get_state_flags": &gtk.getStateFlags,
		"gtk_window_set_titlebar":    &gtk.setTitlebar,
		"gtk_settings_get_default":   &gtk.settingsDefault,
		"g_object_get_property":      &gtk.objectGetProperty,
		"g_value_init":               &gtk.valueInit,
		"g_value_get_string":         &gtk.valueGetString,
		"g_value_unset":              &gtk.valueUnset,

		"gtk_widget_get_style_context":               &gtk.getStyleContext,
		"gtk_style_context_lookup_color":             &gtk.styleLookupColor,
		"gdk_display_get_default":                    &gtk.displayGetDefault,
		"gtk_css_provider_new":                       &gtk.cssProviderNew,
		"gtk_css_provider_load_from_data":            &gtk.cssProviderLoad,
		"gtk_style_context_add_provider_for_display": &gtk.addProviderForDisplay,

		"gtk_window_get_child":            &gtk.windowGetChild,
		"g_menu_new":                      &gtk.menuNew,
		"g_menu_append_section":           &gtk.menuAppendSection,
		"g_menu_append_item":              &gtk.menuAppendItem,
		"g_menu_item_new":                 &gtk.menuItemNew,
		"g_menu_item_set_attribute_value": &gtk.menuItemSetAttribute,
		"g_variant_new_string":            &gtk.variantNewString,
		"g_variant_get_string":            &gtk.variantGetString,
		"g_variant_type_new":              &gtk.variantTypeNew,
		"g_simple_action_new":             &gtk.simpleActionNew,
		"g_simple_action_new_stateful":    &gtk.simpleActionStateful,
		"g_simple_action_group_new":       &gtk.simpleActionGroupNew,
		"g_action_map_add_action":         &gtk.actionMapAdd,
		"gtk_widget_insert_action_group":  &gtk.insertActionGroup,
		"gtk_popover_menu_new_from_model": &gtk.popoverMenuNew,
		"gtk_popover_set_pointing_to":     &gtk.popoverSetPointingTo,
		"gtk_popover_set_has_arrow":       &gtk.popoverSetHasArrow,
		"gtk_popover_popup":               &gtk.popoverPopup,
		"gtk_widget_set_halign":           &gtk.widgetSetHalign,
		"gtk_widget_set_parent":           &gtk.widgetSetParent,
		"gtk_widget_unparent":             &gtk.widgetUnparent,
		"g_signal_connect_data":           &gtk.signalConnect,
		"g_idle_add":                      &gtk.idleAdd,
		"g_object_unref":                  &gtk.objectUnref,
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

// platformHandOff has nothing to do: see native_windows.go.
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
		for _, setting := range []string{"gtk-theme-name", "gtk-application-prefer-dark-theme"} {
			gtk.signalConnect(gtk.settingsDefault(), "notify::"+setting, themeChanged, uintptr(window.ID()), 0, 0)
		}
	})
	window.Show()
}

// styleWindows has libadwaita style GTK's part of the windows, if the desktop's
// apps have it. Otherwise that's GTK 4's own, but for what the desktop's apps,
// of GTK 3, have otherwise (gtk3CSS).
var styleWindows = sync.OnceFunc(func() {
	if !gtk3() {
		if gtk.adwInit != nil {
			gtk.adwInit()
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

// platformFrame is which of the title bar's buttons the user has, and where,
// as GTK says it: "icon:minimize,maximize,close", those before the colon at
// the left; and whether the window is the one in use, to GTK: which is how
// other apps' windows look. With them are the colors of the user's theme, for
// the look that's a GTK theme's (web/static/platform/gtk3.css).
func platformFrame(window application.Window) map[string]any {
	var layout string
	var active bool
	colors := map[string]string{}
	application.InvokeSync(func() {
		settings, w := gtk.settingsDefault(), uintptr(window.NativeWindow())
		if settings == 0 || w == 0 {
			return
		}
		var v gvalue
		gtk.valueInit(&v, gtypeString)
		gtk.objectGetProperty(settings, "gtk-decoration-layout", &v)
		layout = gtk.valueGetString(&v)
		gtk.valueUnset(&v)
		active = gtk.getStateFlags(w)&gtkBackdrop == 0
		if !gtk3() {
			return
		}
		style := gtk.getStyleContext(w)
		for name, theirs := range themeColors {
			var c gdkRGBA
			if gtk.styleLookupColor(style, theirs, &c) {
				colors[name] = cssRGB(float64(c.red), float64(c.green), float64(c.blue))
			}
		}
	})
	return map[string]any{"buttons": layout, "active": active, "colors": colors}
}

// themeColors are the colors GTK 3's themes all have names for, which GTK 4's
// kept, by the page's names for them.
var themeColors = map[string]string{
	"bg":       "theme_bg_color",
	"fg":       "theme_fg_color",
	"base":     "theme_base_color",
	"text":     "theme_text_color",
	"selected": "theme_selected_bg_color",
}

// platformPopup shows a GtkPopoverMenu, as GNOME's apps do. It's GTK's own
// functions, not Wails' menu, as that takes the keys it shows from the page,
// from then on: Ctrl-W would no longer be vim's.
//
// Its items are all of one action, which says which was chosen; one that's
// disabled is of an action there isn't; those of a choice are of another,
// whose state is the one that is.
func platformPopup(_ *application.App, window application.Window, p popup) {
	application.InvokeSync(func() {
		w := uintptr(window.NativeWindow())
		if w == 0 {
			return
		}
		menu, section := gtk.menuNew(), gtk.menuNew()
		appendSection := func() {
			gtk.menuAppendSection(menu, 0, section)
			gtk.objectUnref(section)
		}
		var checked string
		for i, item := range p.Items {
			if item == nil {
				appendSection()
				section = gtk.menuNew()
				continue
			}
			action, index := "run", strconv.Itoa(i)
			switch {
			case item.Disabled:
				action = "none"
			case item.Checked != nil:
				action = "choose"
				if *item.Checked {
					checked = index
				}
			}
			it := gtk.menuItemNew(strings.ReplaceAll(item.Text, "_", "__"), "menu."+action+"::"+index)
			if item.Key != "" {
				gtk.menuItemSetAttribute(it, "accel", gtk.variantNewString(gtkKey(item.Key)))
			}
			gtk.menuAppendItem(section, it)
			gtk.objectUnref(it)
		}
		appendSection()

		actions := gtk.simpleActionGroupNew()
		str := gtk.variantTypeNew("s")
		for _, action := range []uintptr{
			gtk.simpleActionNew("run", str),
			gtk.simpleActionStateful("choose", str, gtk.variantNewString(checked)),
		} {
			gtk.signalConnect(action, "activate", popupChosen, uintptr(window.ID()), 0, 0)
			gtk.actionMapAdd(actions, action)
			gtk.objectUnref(action)
		}

		popover := gtk.popoverMenuNew(menu)
		gtk.objectUnref(menu)
		gtk.insertActionGroup(popover, "menu", actions)
		gtk.objectUnref(actions)
		gtk.widgetSetParent(popover, gtk.windowGetChild(w)) // what the page fills
		button := p.Width > 0
		gtk.popoverSetHasArrow(popover, button)
		if !button {
			gtk.widgetSetHalign(popover, gtkAlignStart) // its corner there, not its middle
		}
		gtk.popoverSetPointingTo(popover, &gdkRectangle{int32(p.X), int32(p.Y), int32(max(p.Width, 1)), int32(max(p.Height, 1))})
		gtk.signalConnect(popover, "closed", popupClosed, uintptr(window.ID()), 0, 0)
		gtk.popoverPopup(popover)
	})
}

// gtkKey is a key as GTK has it: "<Control><Shift>p", for "CmdOrCtrl+Shift+P".
func gtkKey(key string) string {
	parts := strings.Split(key, "+")
	var b strings.Builder
	for _, mod := range parts[:len(parts)-1] {
		if mod == "CmdOrCtrl" || mod == "Ctrl" {
			mod = "Control"
		}
		b.WriteString("<" + mod + ">")
	}
	name := parts[len(parts)-1]
	if len(name) == 1 {
		name = strings.ToLower(name)
	}
	return b.String() + name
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
	themeChanged = purego.NewCallback(func(settings, property, window uintptr) uintptr {
		if w, ok := application.Get().Window.GetByID(uint(window)); ok {
			go tellFrame(w)
		}
		return 0
	})
	popupChosen = purego.NewCallback(func(action, index, window uintptr) uintptr {
		i, err := strconv.Atoi(gtk.variantGetString(index, 0))
		if w, ok := application.Get().Window.GetByID(uint(window)); ok && err == nil {
			go tell(w, "menu", i)
		}
		return 0
	})
	// It goes once GTK is done with it, as what's chosen is told of after.
	popupClosed = purego.NewCallback(func(popover, window uintptr) uintptr {
		gtk.idleAdd(popupGone, popover)
		if w, ok := application.Get().Window.GetByID(uint(window)); ok {
			go tell(w, "menu", nil)
		}
		return 0
	})
	popupGone = purego.NewCallback(func(popover uintptr) uintptr {
		gtk.widgetUnparent(popover)
		return 0 // once
	})
)

// The page moves the window itself (web/src/title-bar.js), with Wails' own message.
func platformDrag(application.Window) {}

// Title bars have none here, or the system shows it.
func platformWindowMenu(application.Window) {}
