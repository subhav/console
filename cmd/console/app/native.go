//go:build !nowails && (windows || (purego && (linux || darwin)))

package app

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// nativeWindow shows the console in windows of the app's own, each the
// platform's web view (WebView2, WebKitGTK, WKWebView): one with no browser
// around it, so its keys are all the console's. Its page is the client
// (client: the one built into this program), which Wails serves in-process
// (from one of nativeOrigins), and which connects to the app at server (host:port)
// with what launch says (its token). It opens one window, and others as
// their pages ask, and returns once all have closed. It keeps a window's
// place as it closes, for the next first one. False: there's no web view
// here, so no window was opened.
//
// What's the platform's own is in native_windows.go, native_linux.go and
// native_darwin.go. On Linux and macOS, Wails has this only with the build
// tag purego: it finds the system's libraries as it runs, with no C compiler
// to build it. The tag nowails leaves it out, on any platform.
func nativeWindow(client fs.FS, server string, launch url.Values, windowFile string, shown *shown) bool {
	if err := noWebView(); err != nil {
		log.Printf("%v: opening a browser window", err)
		return false
	}
	launch.Set("server", server)

	// Windows belong to the thread that made them, or the main one.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var app *application.App
	var newWindow func(page url.Values, at Bounds, placed bool)
	options := application.Options{
		Name:                        "Console",
		DisableDefaultSignalHandler: true, // the app's own: see Run
		LogLevel:                    slog.LevelWarn,
		Assets:                      application.AssetOptions{Handler: http.FileServerFS(client)},
		// What the page asks of its window (web/src/window.js), as a
		// browser's page does with window.close() and document.title.
		RawMessageHandler: func(window application.Window, msg string, from *application.OriginInfo) {
			if from == nil || !ours(from.TopOrigin) && !ours(from.Origin) {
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
			case msg == "drag":
				platformDrag(window)
			case strings.HasPrefix(msg, "menu:"):
				var m popup
				if err := json.Unmarshal([]byte(strings.TrimPrefix(msg, "menu:")), &m); err != nil {
					return
				}
				// The page's pixels are the window's, but for its zoom.
				zoom := window.GetZoom()
				m.X, m.Y, m.Width, m.Height = m.X*zoom, m.Y*zoom, m.Width*zoom, m.Height*zoom
				platformPopup(app, window, m)
			case strings.HasPrefix(msg, "sessions:"):
				shown.set(raised{window}, strings.Split(strings.TrimPrefix(msg, "sessions:"), ","))
			case strings.HasPrefix(msg, "new:"):
				// Beside the one that asks, a little down and to the right.
				at, placed := boundsOf(window)
				at.X, at.Y = at.X+30, at.Y+30
				newWindow(pageFor(launch, strings.TrimPrefix(msg, "new:")), at, placed)
			case strings.HasPrefix(msg, "drop:"):
				// A tab, let go of there: for the window whose tabs are
				// there, or a new one, under the pointer.
				var x, y int
				place, ok := strings.CutPrefix(msg, "drop:")
				at, place, _ := strings.Cut(place, ":")
				if _, err := fmt.Sscanf(at, "%d,%d", &x, &y); !ok || err != nil {
					return
				}
				for _, w := range app.Window.GetAll() {
					if b, ok := boundsOf(w); ok && w.ID() != window.ID() && b.overTabs(x, y) {
						tell(w, "take", place)
						w.Focus()
						return
					}
				}
				b, placed := boundsOf(window)
				b.X, b.Y = x-100, y-20
				newWindow(pageFor(launch, place), b, placed)
			case strings.HasPrefix(msg, "title:"):
				window.SetTitle(strings.TrimPrefix(msg, "title:"))
			case strings.HasPrefix(msg, "open:"):
				// A web link: in the user's browser, not a window of ours.
				if u, err := url.Parse(strings.TrimPrefix(msg, "open:")); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
					app.Browser.OpenURL(u.String())
				}
			}
		},
	}
	platformApp(&options, launch)
	app = application.New(options)
	platformMenu(app)
	// newWindow opens a window with a page launched so, at a place, if it's
	// placed there.
	newWindow = func(page url.Values, at Bounds, placed bool) {
		// Zoom, as in a browser: for the window, kept with its place. This
		// is Ctrl-wheel, which Wails has off; the page asks for the keys'.
		opts := application.WebviewWindowOptions{
			Title: "Console", URL: "/#" + page.Encode(), Width: 900, Height: 600, MinWidth: 360, MinHeight: 240, ZoomControlEnabled: true,
		}
		platformWindow(&opts)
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
		platformShow(window)
		// For the title bar, which the page draws.
		tellFrame := func(*application.WindowEvent) {
			tell(window, "frame", map[string]any{
				"maximized": window.IsMaximised(), "fullscreen": window.IsFullscreen(), "buttons": platformButtons(),
			})
		}
		for _, event := range []events.WindowEventType{
			events.Common.WindowMaximise, events.Common.WindowUnMaximise, events.Common.WindowRestore,
			events.Common.WindowFullscreen, events.Common.WindowUnFullscreen, events.Common.WindowRuntimeReady,
		} {
			window.OnWindowEvent(event, tellFrame)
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

	stop := make(chan struct{})
	go watchThread(application.InvokeAsync, 5*time.Second, 4*time.Second, stop)
	if err := app.Run(); err != nil {
		log.Println("window:", err)
	}
	close(stop)
	log.Print("the last window has gone")
	return true
}

// popup is a menu a page asks for (web/src/window.js), of the system's: under
// the button at a place in the window, or where the user right-clicked, if
// that has no size. platformPopup shows it, and tells the page which item is
// chosen: "menu", with its index; and, null, that it's closed.
type popup struct {
	X, Y, Width, Height float64
	Items               []*popupItem // nil: a line
}

type popupItem struct {
	Text     string
	Key      string // that does the same, as Wails has it: to show, not to take
	Disabled bool
	Checked  *bool // of a choice between a few, whether it's this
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

// ours reports whether a URL, or an origin, is of a window's page.
func ours(url string) bool {
	return slices.ContainsFunc(nativeOrigins, func(o string) bool { return strings.HasPrefix(url+"/", o+"/") })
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
