package app

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows/registry"
)

// pageOrigin is where Wails serves the window's page from, in-process: no
// server, and no port.
const pageOrigin = "http://" + nativeOrigin

// nativeWindow shows the console in windows of the app's own, each a
// WebView2: one with no browser around it, so its keys are all the
// console's. Its page is the client (client: the one built into this
// program), which connects to the app at server (host:port) with what
// launch says (its token). It opens one window, and others as their
// pages ask, and returns once all have closed. It keeps a window's place as
// it closes, for the next first one. False: there's no WebView2 here, so
// no window was opened.
func nativeWindow(client fs.FS, server string, launch url.Values, windowFile string, shown *shown) bool {
	if !hasWebView2() {
		log.Print("no WebView2 runtime: opening a browser window")
		return false
	}
	launch.Set("server", server)

	// Windows' windows belong to the thread that made them.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var app *application.App
	var newWindow func(page url.Values, at Bounds, placed bool)
	app = application.New(application.Options{
		Name:                        "Console",
		DisableDefaultSignalHandler: true, // the app's own: see Run
		LogLevel:                    slog.LevelWarn,
		Assets:                      application.AssetOptions{Handler: http.FileServerFS(client)},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webviewDataDir(),
			// The page, from its own origin, connects to the app on
			// 127.0.0.1, which Chromium's Local Network Access checks
			// block as a public page reaching a private address. Edge
			// 159's WebView2 doesn't enforce them for this page (see
			// tools/webview2-test in commit 45b4841); a later one might.
			DisabledFeatures: []string{"LocalNetworkAccessChecks"},
		},
		// What the page asks of its window (web/src/window.js), as a
		// browser's page does with window.close() and document.title.
		RawMessageHandler: func(window application.Window, msg string, from *application.OriginInfo) {
			if from == nil || (from.TopOrigin != pageOrigin && !strings.HasPrefix(from.TopOrigin, pageOrigin+"/")) {
				return
			}
			switch {
			case msg == "close":
				log.Print("the page asks to close its window")
				window.Close()
			case msg == "fullscreen":
				window.ToggleFullscreen()
			case strings.HasPrefix(msg, "zoom:"):
				window.SetZoom(zoomed(window.GetZoom(), strings.TrimPrefix(msg, "zoom:")))
			case msg == "minimize":
				window.Minimise()
			case msg == "maximize":
				window.ToggleMaximise()
			case strings.HasPrefix(msg, "sessions:"):
				shown.set(raised{window}, strings.Split(strings.TrimPrefix(msg, "sessions:"), ","))
			case strings.HasPrefix(msg, "new:"):
				// Beside the one that asks, a little down and to the right.
				at, placed := boundsOf(window)
				at.X, at.Y = at.X+30, at.Y+30
				newWindow(pageFor(launch, strings.TrimPrefix(msg, "new:")), at, placed)
			case strings.HasPrefix(msg, "title:"):
				window.SetTitle(strings.TrimPrefix(msg, "title:"))
			case strings.HasPrefix(msg, "open:"):
				// A web link: in the user's browser, not a window of ours.
				if u, err := url.Parse(strings.TrimPrefix(msg, "open:")); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
					app.Browser.OpenURL(u.String())
				}
			}
		},
	})
	// newWindow opens a window with a page launched so, at a place, if it's
	// placed there.
	newWindow = func(page url.Values, at Bounds, placed bool) {
		// Zoom, as in a browser: for the window, kept with its place. This
		// is Ctrl-wheel, which Wails has off; the page asks for the keys'.
		opts := application.WebviewWindowOptions{
			Title: "Console", URL: "/#" + page.Encode(), Width: 900, Height: 600, MinWidth: 360, MinHeight: 240, ZoomControlEnabled: true,
			// The page draws the title bar, with its tabs in it
			// (web/src/tab-strip.js). Windows still gives the window its
			// shadow and corners; and the parts of the page that say so
			// (app-region: drag) move it, as a title bar does.
			Frameless: true,
			Windows:   application.WindowsWindow{NonClientRegionSupport: true},
		}
		if at.Zoom > 0 {
			opts.Zoom = at.Zoom
		}
		if placed {
			opts.InitialPosition = application.WindowXY
			opts.X, opts.Y, opts.Width, opts.Height = at.X, at.Y, at.Width, at.Height
			if at.Maximized {
				opts.StartState = application.WindowStateMaximised
			}
		}
		window := app.Window.NewWithOptions(opts)
		// For the title bar's button, and its height.
		tellMaximized := func(*application.WindowEvent) {
			tell(window, "maximized", window.IsMaximised())
		}
		for _, event := range []events.WindowEventType{events.Common.WindowMaximise, events.Common.WindowUnMaximise, events.Common.WindowRestore, events.Common.WindowRuntimeReady} {
			window.OnWindowEvent(event, tellMaximized)
		}
		// A hook, which runs before the window goes, not a listener, which may
		// run after: listeners run concurrently with Wails' own, which
		// destroys the window.
		window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
			log.Print("the window is closing")
			shown.set(raised{window}, nil)
			b, ok := boundsOf(window)
			if !ok {
				// Its place as it was, to go back to.
				zoom := b.Zoom
				b = at
				b.Zoom = zoom
				if window.IsMaximised() {
					b.Maximized = placed
				}
			}
			if err := saveWindow(windowFile, b); err != nil {
				log.Println("keeping the window's place:", err)
			}
		})
	}
	last, placed := loadWindow(windowFile)
	newWindow(launch, last, placed)
	// To each page, as an event (web/src/window.js).
	go watchAccent(func(color string) {
		for _, window := range app.Window.GetAll() {
			tell(window, "accent", color)
		}
	})

	if err := app.Run(); err != nil {
		log.Println("window:", err)
	}
	log.Print("the last window has gone")
	return true
}

// raised is a window that can be brought to the front.
type raised struct{ application.Window }

func (w raised) Raise(session string) {
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Focus()
	tell(w.Window, "show", session)
}

// tell sends a window's page an event (web/src/window.js).
func tell(window application.Window, event string, detail any) {
	b, err := json.Marshal(detail)
	if err != nil {
		return
	}
	window.ExecJS(fmt.Sprintf(`dispatchEvent(new CustomEvent(%q, {detail: %s}))`, event, b))
}

// boundsOf is where a window is, and its zoom. False: it's maximized,
// minimized or full screen, so only its zoom is known, not its place.
func boundsOf(window application.Window) (Bounds, bool) {
	b := Bounds{Zoom: window.GetZoom()}
	if window.IsMinimised() || window.IsMaximised() || window.IsFullscreen() {
		return b, false
	}
	b.X, b.Y = window.Position()
	b.Width, b.Height = window.Size()
	return b, true
}

// hasWebView2 reports whether the WebView2 runtime is installed, as
// Microsoft says to find out: its version in the registry, machine-wide or
// for this user. Windows 11 has it; Windows 10 mostly does.
func hasWebView2() bool {
	const client = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, k := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + client},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + client},
		{registry.CURRENT_USER, `Software\` + client},
	} {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := key.GetStringValue("pv")
		key.Close()
		if err == nil && v != "" && v != "0.0.0.0" {
			return true
		}
	}
	return false
}

// webviewDataDir is where WebView2 keeps the window's browser data.
func webviewDataDir() string {
	dir, err := os.UserCacheDir() // %LocalAppData%
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "raggedy-console", "webview")
}
