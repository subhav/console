//go:build purego && !nowails

package app

import (
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func platformApp(options *application.Options, _ url.Values) {
	options.Linux.ProgramName = "raggedy-console" // as the desktop entry is called: see install.sh
	if gtk3Look() {
		gtk.setenv("GTK_CSS_DEBUG", "1", 1) // or it doesn't keep what styleString writes: see fade
		if gtk.initCheck() {                // sooner than Wails does
			theme.wear(worn)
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
		watchTabs(w, window.ID())
	})
	window.Show()
}

// worn is whether the windows are light or dark, as set: on GTK's thread.
var worn string

// platformAppearance has GTK be light or dark, and through it the pages
// (prefers-color-scheme). Before there are windows, it's kept for the first.
func platformAppearance(set string, windows []application.Window) {
	worn = set
	switch {
	case windows == nil:
	case gtk3Look():
		theme.wear(set)
	case gtk.adwInit != nil:
		gtk.adwSetColorScheme(gtk.adwStyle(), adwColorScheme(set))
	default:
		preferDark(set)
	}
}

// adwColorScheme is what libadwaita calls one: an AdwColorScheme.
func adwColorScheme(appearance string) int32 {
	return map[string]int32{"light": 1, "dark": 4}[appearance] // forced; or 0, the system's
}

// preferDark has GTK's own theme be dark or light, if that's set.
func preferDark(appearance string) {
	const setting = "gtk-application-prefer-dark-theme"
	if appearance == "" {
		gtk.resetSetting(gtk.settingsDefault(), setting)
		return
	}
	setBool(setting, appearance == "dark")
}

// platformTheme is Windows'.
func platformTheme() application.Theme { return application.SystemDefault }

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
			gtk.adwSetColorScheme(gtk.adwStyle(), adwColorScheme(worn))
			gtk.signalConnect(gtk.adwStyle(), "notify::high-contrast", settingChanged, 0, 0, 0)
		} else {
			preferDark(worn)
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
	if gtk3Look() {
		setBool("gtk-application-prefer-dark-theme", dark)
	}
}

// gtk3CSS has the lower corners round, as GNOME's own apps had them by then;
// and menus of the window's color, not the white of a field, which is for the
// item pointed at (in the dark, a lighter gray). A menu of one item is as high
// as that: GTK has them scroll, so they'd be as high as a scrollbar's slider at
// least, which isn't there. (libadwaita has seen to that.)
const gtk3CSS = `
popover.menu scrollbar slider { min-height: 0; }
window.csd:not(.maximized):not(.fullscreen):not(.tiled) { border-radius: 8px; }
popover.menu > contents, popover.menu > arrow { background-color: @theme_bg_color; }
popover.menu modelbutton:hover, popover.menu modelbutton:selected { background-color: shade(@theme_bg_color, 1.25); }
`

// platformMenu is for a Mac's menu bar: a window's menu is in it, here.
func platformMenu(*application.App) {}

// platformFrame is how the user has their desktop: the font for code; which
// drawing of the theme is the latest; and as GTK says it,
//   - the title bar's buttons, "icon:minimize,maximize,close", those before the
//     colon at the left;
//   - whether they need more contrast, which a GTK 3 theme has itself;
//   - whether a cursor is steady, and doesn't blink;
//   - whether the window is the active one, as other apps' windows look.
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

func setBool(name string, to bool) {
	var v gvalue
	gtk.valueInit(&v, gtypeBool)
	if to {
		v.data[0] = 1
	}
	gtk.objectSetProperty(gtk.settingsDefault(), name, &v)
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
		if !theme.dressing {
			theme.wear("") // it's not to be another while one's set: see wear
		}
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
