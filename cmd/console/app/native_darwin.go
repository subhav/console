//go:build purego && !nowails

package app

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// noWebView is nil: a Mac has WKWebView.
func noWebView() error { return nil }

func platformApp(opts *application.Options, page url.Values) {
	opts.Mac.ApplicationShouldTerminateAfterLastWindowClosed = true
	useSystemLook()
	if version, err := syscall.Sysctl("kern.osproductversion"); err == nil && hasGlass(version) {
		page.Set("material", "glass")
	}
}

// useSystemLook has WebKit let the page use the system's glass, and the colors
// the user chose, which it keeps from sites. There's no API for that: it's a
// setting it reads as it starts, given for only as long as this runs. A WebKit
// that doesn't know it leaves the page as the page draws itself.
func useSystemLook() {
	on := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"), nsString("YES"), nsString("WebKitDebugUseSystemAppearance"))
	class("NSUserDefaults").Send(sel("standardUserDefaults")).Send(sel("registerDefaults:"), on)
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

// platformFrame has nothing more: the system draws the title bar's buttons.
func platformFrame(application.Window) map[string]any { return nil }

// menuBar is what the menu bar has of the console's, made of the page's
// actions (web/src/actions.js) by npm run keymap.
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
	bar.AddRole(application.AppMenu)
	menus := map[string]*application.Menu{}
	for _, m := range ours {
		menu := bar.AddSubmenu(m.Title)
		menus[m.Title] = menu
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
		if m.Title == "Shell" {
			bar.AddRole(application.EditMenu) // after it, as every app has it
		}
	}
	view := menus["View"]
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	bar.AddRole(application.WindowMenu)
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

// The page moves the window itself (web/src/title-bar.js), with Wails' own message.
func platformDrag(application.Window) {}

// platformTitleClick does what a click of the title bar does: a second.
func platformTitleClick(window application.Window, click string) {
	if click == "double" {
		window.ToggleMaximise()
	}
}
