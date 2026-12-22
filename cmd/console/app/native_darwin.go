//go:build purego

package app

import (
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

// platformMenu fills the menu bar, which has all a Mac's app can do. Copy
// and paste work only from one that has them. What's the console's is for
// the page in front to do (commands in web/src/app-window.js); a key there
// is the page's first, so it's done once.
func platformMenu(app *application.App) {
	bar := app.NewMenu()
	bar.AddRole(application.AppMenu)
	item := func(menu *application.Menu, label, key, command string) {
		it := menu.Add(label).OnClick(func(*application.Context) {
			if window := app.Window.Current(); window != nil {
				tell(window, "command", command)
			}
		})
		if key != "" {
			it.SetAccelerator(key)
		}
	}
	shell := bar.AddSubmenu("Shell") // as Terminal has it
	item(shell, "New Window", "CmdOrCtrl+N", "newWindow")
	item(shell, "New Tab", "CmdOrCtrl+T", "newTab")
	shell.AddSeparator()
	item(shell, "Go to Session or Host…", "CmdOrCtrl+Shift+P", "places")
	item(shell, "Detach from Session", "", "detach")
	shell.AddSeparator()
	item(shell, "Close Tab", "CmdOrCtrl+W", "closeTab")
	bar.AddRole(application.EditMenu)
	view := bar.AddSubmenu("View")
	item(view, "Find…", "CmdOrCtrl+F", "find")
	item(view, "Show or Hide Variables", "", "variables")
	view.AddSeparator()
	view.AddRole(application.ResetZoom)
	view.AddRole(application.ZoomIn)
	view.AddRole(application.ZoomOut)
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	bar.AddRole(application.WindowMenu)
	app.Menu.SetApplicationMenu(bar)
}
