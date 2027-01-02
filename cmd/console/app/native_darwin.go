//go:build purego && !nowails

package app

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// noWebView is nil: a Mac has WKWebView.
func noWebView() error { return nil }

func platformApp(opts *application.Options, page *launch) {
	opts.Mac.ApplicationShouldTerminateAfterLastWindowClosed = true
	// Before a page has any of its files, as it's too late for a style sheet
	// that's been read; and Wails has the web view only once it's loading.
	opts.Assets.Middleware = func(files http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				application.InvokeSync(func() {
					useAppearance()
					useSystemLook()
				})
			}
			files.ServeHTTP(w, r)
		})
	}
	if version, err := syscall.Sysctl("kern.osproductversion"); err == nil && hasGlass(version) {
		page.Material = "glass"
	}
}

// useSystemLook lets pages use the system's glass, and other materials, which
// WebKit keeps from sites: it has no public way to say so. A WebKit without
// this one leaves a page as it draws itself.
func useSystemLook() {
	use := sel("_setUseSystemAppearance:")
	each := func(array objc.ID, do func(objc.ID)) {
		for i := range objc.Send[uint](array, sel("count")) {
			do(array.Send(sel("objectAtIndex:"), i))
		}
	}
	each(class("NSApplication").Send(sel("sharedApplication")).Send(sel("windows")), func(window objc.ID) {
		each(window.Send(sel("contentView")).Send(sel("subviews")), func(view objc.ID) {
			if objc.Send[bool](view, sel("respondsToSelector:"), use) {
				view.Send(use, true)
			}
		})
	})
}

// hasGlass is whether windows are macOS 26's, by the version it tells this
// program: the page's bar is then as its toolbars are. It gives a program the
// windows, and the version, that were usual with the SDK it says it was built
// with. Go's linker says: 26 since Go 1.27, whose -ldflags=-macsdk=15.0 has it
// say another; and 12 before, to which macOS 26 says it's 16.
func hasGlass(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n >= 26
}

// platformHandOff has nothing to do: see native_windows.go.
func platformHandOff() {}

// platformWindow has the page draw its bar in the title bar's place, around
// the system's own buttons, which stay.
func platformWindow(opts *application.WebviewWindowOptions) {
	opts.Mac.TitleBar = application.MacTitleBarHiddenInsetUnified
}

func platformShow(application.Window) {}

// appearance is the app's, as set.
var appearance atomic.Value

// platformAppearance has all of the app be light or dark, which its pages are told
// of (prefers-color-scheme). Before there are windows, it's kept for the first.
func platformAppearance(set string, windows []application.Window) {
	appearance.Store(set)
	if windows != nil {
		useAppearance()
	}
}

func useAppearance() {
	var as objc.ID // nil: the system's
	switch appearance.Load() {
	case "light":
		as = class("NSAppearance").Send(sel("appearanceNamed:"), nsString("NSAppearanceNameAqua"))
	case "dark":
		as = class("NSAppearance").Send(sel("appearanceNamed:"), nsString("NSAppearanceNameDarkAqua"))
	}
	class("NSApplication").Send(sel("sharedApplication")).Send(sel("setAppearance:"), as)
}

// platformTheme is Windows'.
func platformTheme() application.Theme { return application.SystemDefault }

// platformFrame has nothing more: the system draws the title bar's buttons.
func platformFrame(application.Window, *frame) {}

// menuBar is what the menu bar has of the console's, made of the page's
// actions (web/src/app/actions.js) by npm run keymap.
//
//go:embed menubar.json
var menuBar []byte

// platformMenu fills the menu bar, which has all a Mac's app can do. Copy
// and paste work only from one that has them. What's the console's is for
// the page in front to do; a key there is the page's first, so it's done
// once.
func platformMenu(app *application.App) {
	var ours []struct {
		Title string
		Items []*struct{ Action, Title, Key string } // nil: a line
	}
	if err := json.Unmarshal(menuBar, &ours); err != nil {
		panic(err) // it's ours: a test checks it
	}
	bar := app.NewMenu()
	menus := map[string]*application.Menu{}
	for i, m := range ours {
		if m.Title == "Help" {
			bar.AddRole(application.WindowMenu) // before it, as every app has it
		}
		menu := bar.AddSubmenu(m.Title)
		menus[m.Title] = menu
		if i == 0 { // the app's own, as Wails' AppMenu has it, but for its settings
			menu.AddRole(application.About).AddSeparator()
		}
		for _, item := range m.Items {
			if item == nil {
				menu.AddSeparator()
				continue
			}
			it := menu.Add(item.Title).OnClick(func(*application.Context) {
				if window := app.Window.Current(); window != nil {
					tell(window, "action", item.Action)
				}
			})
			if item.Key != "" {
				it.SetAccelerator(item.Key)
			}
		}
		if i == 0 {
			menu.AddSeparator()
			menu.AddRole(application.ServicesMenu).AddSeparator()
			menu.AddRole(application.Hide).AddRole(application.HideOthers).AddRole(application.UnHide).AddSeparator()
			menu.AddRole(application.Quit)
		}
		if m.Title == "Shell" {
			bar.AddRole(application.EditMenu) // after it, as every app has it
		}
	}
	view := menus["View"]
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	app.Menu.SetApplicationMenu(bar)
}

// platformPopup shows an NSMenu, under its button. A menu there has its keys
// only while it's open.
func platformPopup(app *application.App, window application.Window, p popup) {
	menu, ok := app.ContextMenu.Get("page")
	if !ok {
		menu = app.ContextMenu.New()
		app.ContextMenu.Add("page", menu)
	}
	menu.Clear()
	for i, item := range p.Items {
		if item == nil {
			menu.AddSeparator()
			continue
		}
		var it *application.MenuItem
		if item.Checked != nil {
			it = menu.AddRadio(item.Text, *item.Checked)
		} else {
			it = menu.Add(item.Text)
		}
		if item.Key != "" {
			it.SetAccelerator(item.Key)
		}
		it.SetEnabled(!item.Disabled)
		it.OnClick(func(*application.Context) { tell(window, "menu", i) })
	}
	y := p.Y + p.Height
	if p.Height > 0 {
		y += 4 // as AppKit's own are, under a toolbar's button
	}
	window.OpenContextMenu(&application.ContextMenuData{Id: "page", X: int(p.X), Y: int(y)})
	tell(window, "menu", nil)
}

// The page moves the window itself (web/src/app/title-bar.js), with Wails' own message.
func platformDrag(application.Window) {}

// platformOverTabs isn't known: it's worked out from where the windows are.
func platformOverTabs(application.Window) (at point, over, known bool) { return point{}, false, false }

// platformPicture isn't asked for: outside its window, a dragged tab isn't seen.
func platformPicture(tabPicture) error { return nil }

func platformFloat(application.Window, bool) {}

// platformTitleClick does what a click of the title bar does: a second.
func platformTitleClick(window application.Window, click string) {
	if click == "double" {
		window.ToggleMaximise()
	}
}
