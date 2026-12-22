//go:build purego

package app

import (
	_ "embed"
	"encoding/json"
	"net/url"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// noWebView is nil: a Mac has WKWebView.
func noWebView() error { return nil }

func platformApp(opts *application.Options, launch url.Values) {
	opts.Mac.ApplicationShouldTerminateAfterLastWindowClosed = true
}

// platformWindow has the page draw its bar in the title bar's place, around
// the system's own buttons, which stay.
func platformWindow(opts *application.WebviewWindowOptions) {
	opts.Mac.TitleBar = application.MacTitleBarHiddenInsetUnified
}

func platformShow(application.Window) {}

// platformButtons is "": the system draws them.
func platformButtons() string { return "" }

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
	view.AddRole(application.ResetZoom)
	view.AddRole(application.ZoomIn)
	view.AddRole(application.ZoomOut)
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	bar.AddRole(application.WindowMenu)
	app.Menu.SetApplicationMenu(bar)
}
