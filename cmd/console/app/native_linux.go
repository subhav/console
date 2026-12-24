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
	initCheck         func() bool
	settingsDefault   func() uintptr
	objectGetProperty func(object uintptr, name string, value *gvalue)
	objectSetProperty func(object uintptr, name string, value *gvalue)
	valueInit         func(value *gvalue, gtype uintptr) *gvalue
	valueGetString    func(value *gvalue) string
	valueUnset        func(value *gvalue)
	adwInit           func() // nil without libadwaita, as the next two
	adwStyle          func() uintptr
	adwHighContrast   func(style uintptr) bool

	displayGetDefault     func() uintptr
	cssProviderNew        func() uintptr
	cssProviderLoad       func(provider uintptr, css string, length int)
	addProviderForDisplay func(display, provider uintptr, priority uint32)

	// For drawing the theme, with those of Pango's and Cairo's that takes.
	setenv           func(name, value string, overwrite int32) int32
	objectNew        func(gtype uintptr, property, value string, end uintptr) uintptr
	objectRefSink    func(object uintptr) uintptr
	resetSetting     func(settings uintptr, name string)
	boxType          func() uintptr
	addClass         func(widget uintptr, class string)
	setStateFlags    func(widget uintptr, flags uint32, clear bool)
	setSizeRequest   func(widget uintptr, width, height int32)
	measure          func(widget uintptr, orientation, forSize int32, least, natural *int32, leastBaseline, naturalBaseline uintptr)
	styleContext     func(widget uintptr) uintptr
	styleSetScale    func(style uintptr, scale int32)
	styleColor       func(style uintptr, color *[4]float32)
	styleBorder      func(style uintptr, border *[4]int16)
	stylePadding     func(style uintptr, border *[4]int16)
	styleMargin      func(style uintptr, border *[4]int16)
	styleLookupColor func(style uintptr, name string, color *[4]float32) bool
	styleString      func(style uintptr, flags uint32) string
	renderBackground func(style, cr uintptr, x, y, width, height float64)
	renderFrame      func(style, cr uintptr, x, y, width, height float64)
	pangoContext     func(widget uintptr) uintptr
	pangoDPI         func(context uintptr) float64
	pangoMetrics     func(context, font, language uintptr) uintptr
	metricsUnref     func(metrics uintptr)
	fontAscent       func(metrics uintptr) int32
	fontDescent      func(metrics uintptr) int32
	surfaceCreate    func(format, width, height int32) uintptr
	surfaceSetScale  func(surface uintptr, x, y float64)
	surfaceFlush     func(surface uintptr)
	surfaceData      func(surface uintptr) *uint32
	surfaceDestroy   func(surface uintptr)
	cairoCreate      func(surface uintptr) uintptr
	cairoDestroy     func(cr uintptr)

	// For the title bar's clicks.
	gestureClickNew     func() uintptr
	gestureSetButton    func(gesture uintptr, button uint32)
	controllerSetPhase  func(controller uintptr, phase int32)
	controllerEvent     func(controller uintptr) uintptr
	widgetAddController func(widget, controller uintptr)
	eventRef            func(event uintptr) uintptr
	eventUnref          func(event uintptr)
	nativeGetSurface    func(native uintptr) uintptr
	toplevelLower       func(toplevel uintptr) bool
	toplevelWindowMenu  func(toplevel, event uintptr) bool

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

type gdkRectangle struct{ x, y, width, height int32 }

const (
	gtypeBool         = 5 << 2  // G_TYPE_BOOLEAN
	gtypeString       = 16 << 2 // G_TYPE_STRING
	gtkAlignStart     = 1
	gtkPhaseCapture   = 1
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
		"gtk_init_check":             &gtk.initCheck,
		"gtk_settings_get_default":   &gtk.settingsDefault,
		"g_object_get_property":      &gtk.objectGetProperty,
		"g_object_set_property":      &gtk.objectSetProperty,
		"g_value_init":               &gtk.valueInit,
		"g_value_get_string":         &gtk.valueGetString,
		"g_value_unset":              &gtk.valueUnset,

		"gdk_display_get_default":                    &gtk.displayGetDefault,
		"gtk_css_provider_new":                       &gtk.cssProviderNew,
		"gtk_css_provider_load_from_data":            &gtk.cssProviderLoad,
		"gtk_style_context_add_provider_for_display": &gtk.addProviderForDisplay,

		"setenv":                             &gtk.setenv,
		"g_object_new":                       &gtk.objectNew,
		"g_object_ref_sink":                  &gtk.objectRefSink,
		"gtk_settings_reset_property":        &gtk.resetSetting,
		"gtk_box_get_type":                   &gtk.boxType,
		"gtk_widget_add_css_class":           &gtk.addClass,
		"gtk_widget_set_state_flags":         &gtk.setStateFlags,
		"gtk_widget_set_size_request":        &gtk.setSizeRequest,
		"gtk_widget_measure":                 &gtk.measure,
		"gtk_widget_get_style_context":       &gtk.styleContext,
		"gtk_style_context_set_scale":        &gtk.styleSetScale,
		"gtk_style_context_get_color":        &gtk.styleColor,
		"gtk_style_context_get_border":       &gtk.styleBorder,
		"gtk_style_context_get_padding":      &gtk.stylePadding,
		"gtk_style_context_get_margin":       &gtk.styleMargin,
		"gtk_style_context_lookup_color":     &gtk.styleLookupColor,
		"gtk_style_context_to_string":        &gtk.styleString,
		"gtk_render_background":              &gtk.renderBackground,
		"gtk_render_frame":                   &gtk.renderFrame,
		"gtk_widget_get_pango_context":       &gtk.pangoContext,
		"pango_cairo_context_get_resolution": &gtk.pangoDPI,
		"pango_context_get_metrics":          &gtk.pangoMetrics,
		"pango_font_metrics_unref":           &gtk.metricsUnref,
		"pango_font_metrics_get_ascent":      &gtk.fontAscent,
		"pango_font_metrics_get_descent":     &gtk.fontDescent,
		"cairo_image_surface_create":         &gtk.surfaceCreate,
		"cairo_surface_set_device_scale":     &gtk.surfaceSetScale,
		"cairo_surface_flush":                &gtk.surfaceFlush,
		"cairo_image_surface_get_data":       &gtk.surfaceData,
		"cairo_surface_destroy":              &gtk.surfaceDestroy,
		"cairo_create":                       &gtk.cairoCreate,
		"cairo_destroy":                      &gtk.cairoDestroy,

		"gtk_gesture_click_new":                      &gtk.gestureClickNew,
		"gtk_gesture_single_set_button":              &gtk.gestureSetButton,
		"gtk_event_controller_set_propagation_phase": &gtk.controllerSetPhase,
		"gtk_event_controller_get_current_event":     &gtk.controllerEvent,
		"gtk_widget_add_controller":                  &gtk.widgetAddController,
		"gdk_event_ref":                              &gtk.eventRef,
		"gdk_event_unref":                            &gtk.eventUnref,
		"gtk_native_get_surface":                     &gtk.nativeGetSurface,
		"gdk_toplevel_lower":                         &gtk.toplevelLower,
		"gdk_toplevel_show_window_menu":              &gtk.toplevelWindowMenu,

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
		purego.RegisterLibFunc(&gtk.adwStyle, adw, "adw_style_manager_get_default")
		purego.RegisterLibFunc(&gtk.adwHighContrast, adw, "adw_style_manager_get_high_contrast")
	}
	return nil
})

func platformApp(options *application.Options, _ url.Values) {
	if gtk3Look() {
		gtk.setenv("GTK_CSS_DEBUG", "1", 1) // or it doesn't keep what styleString writes: see fade
		if gtk.initCheck() {                // sooner than Wails does
			theme.draw()
		}
		options.Assets.Handler = theme.over(options.Assets.Handler)
	}
}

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
	dark := gtk3Look() && theme.dark()
	application.InvokeSync(func() {
		w := uintptr(window.NativeWindow())
		if w == 0 {
			return // gone already
		}
		styleWindows()
		beDark(dark)
		titlebar := gtk.boxNew(0, 0)
		gtk.setVisible(titlebar, false)
		gtk.setTitlebar(w, titlebar)
		gtk.setOverflow(w, gtkOverflowHidden) // the page's corners, too
		gtk.signalConnect(w, "state-flags-changed", stateChanged, uintptr(window.ID()), 0, 0)
		click := gtk.gestureClickNew()
		gtk.gestureSetButton(click, 3)
		gtk.controllerSetPhase(click, gtkPhaseCapture) // before the page
		gtk.signalConnect(click, "pressed", rightPressed, 0, 0, 0)
		gtk.widgetAddController(w, click)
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
	gtk.signalConnect(gtk.settingsDefault(), "notify::gtk-theme-name", themeChanged, 0, 0, 0)
})

// beDark has GTK, and through it the page (prefers-color-scheme), be dark or
// light, as the theme is: GTK goes by its name, which needn't say.
func beDark(dark bool) {
	if !gtk3Look() {
		return
	}
	v := gvalue{}
	gtk.valueInit(&v, gtypeBool)
	if dark {
		v.data[0] = 1
	}
	gtk.objectSetProperty(gtk.settingsDefault(), "gtk-application-prefer-dark-theme", &v)
}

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

// platformFrame is how the user has their desktop, as GTK says it: which of the
// title bar's buttons there are, and where, "icon:minimize,maximize,close",
// those before the colon at the left; whether a cursor blinks; whether they
// need more contrast, which a GTK 3 theme has itself; and which drawing of the
// theme is the latest. And it's whether the window is the one in
// use, to GTK: which is how other apps' windows look.
func platformFrame(window application.Window) map[string]any {
	state := map[string]any{"mono": monoFont()}
	if gtk3Look() {
		_, state["theme"] = theme.current()
	}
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

// platformTitleClick does what the user has a click of the title bar do, as GTK
// does for its own title bars.
func platformTitleClick(window application.Window, click string) {
	if click != "double" && click != "middle" && click != "right" {
		return
	}
	var action string
	application.InvokeSync(func() {
		w := uintptr(window.NativeWindow())
		if w == 0 {
			return
		}
		action = settingString("gtk-titlebar-" + click + "-click")
		switch surface := gtk.nativeGetSurface(w); action {
		case "lower":
			gtk.toplevelLower(surface)
		case "menu":
			if rightPress != 0 {
				gtk.toplevelWindowMenu(surface, rightPress)
			}
		}
	})
	switch action {
	case "toggle-maximize":
		window.ToggleMaximise()
	case "minimize":
		window.Minimise()
	}
}

// rightPress is the last press of the mouse's right button, in any window: what
// the system wants, to show a window's menu for.
var rightPress uintptr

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
	settingChanged = purego.NewCallback(func(settings, property, _ uintptr) uintptr {
		go tellFrames()
		return 0
	})
	themeChanged = purego.NewCallback(func(settings, property, _ uintptr) uintptr {
		gtk.resetSetting(gtk.settingsDefault(), "gtk-application-prefer-dark-theme") // from the last one's: see beDark
		theme.draw()
		go func() {
			dark := theme.dark()
			application.InvokeSync(func() { beDark(dark) })
			tellFrames()
		}()
		return 0
	})
	rightPressed = purego.NewCallback(func(gesture uintptr) uintptr {
		if rightPress != 0 {
			gtk.eventUnref(rightPress)
		}
		if rightPress = gtk.controllerEvent(gesture); rightPress != 0 {
			gtk.eventRef(rightPress)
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

func tellFrames() {
	for _, w := range application.Get().Window.GetAll() {
		tellFrame(w)
	}
}

// The page moves the window itself (web/src/title-bar.js), with Wails' own message.
func platformDrag(application.Window) {}
