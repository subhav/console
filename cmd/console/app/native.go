//go:build !nowails && (windows || (purego && (linux || darwin)))

package app

import (
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// native shows the console in windows of the app's own, each the
// platform's web view (WebView2, WebKitGTK, WKWebView): one with no browser
// around it, so its keys are all the console's. Its page is the client
// (Config.Client: the one built into this program), which Wails serves
// in-process (from one of nativeOrigins), and which connects to the app.
//
// One app has all the windows: another that's launched has the one running
// open its window (single.go).
//
// What's the platform's own is in native_windows.go, native_linux.go and
// native_darwin.go. On Linux and macOS, Wails has this only with the build
// tag purego: it finds the system's libraries as it runs, with no C compiler
// to build it. The tag nowails leaves it out, on any platform.
type native struct {
	config Config
	app    *application.App
	page   url.Values // what each page is launched with, besides its place
	shown  *shown
	ready  chan struct{} // closed once the first window is there
	ended  atomic.Bool   // the last has gone
}

// newNative readies the app's windows, on the thread that is to run them.
// Nil: there's no web view here. If an app is running that can open the
// window, it's asked to, and this process exits.
func newNative(c Config) *native {
	if err := noWebView(); err != nil {
		log.Printf("%v: opening a browser window", err)
		return nil
	}
	// Windows belong to the thread that made them, or the main one.
	runtime.LockOSThread()
	n := &native{config: c, page: url.Values{}, ready: make(chan struct{})}
	options := application.Options{
		Name:                        "Console",
		DisableDefaultSignalHandler: true, // the app's own: see Run
		LogLevel:                    slog.LevelWarn,
		Assets:                      application.AssetOptions{Handler: http.FileServerFS(c.Client)},
		RawMessageHandler:           n.asked,
	}
	platformApp(&options, n.page)
	n.app = n.join(options)
	platformMenu(n.app)
	return n
}

// run opens a window, on a page launched with what launch says, for the app
// at server (host:port), and others as their pages ask, and returns once all
// have closed.
func (n *native) run(server string, launch url.Values, shown *shown) {
	maps.Copy(n.page, launch)
	n.page.Set("server", server)
	n.shown = shown
	last, placed := loadWindow(n.config.WindowFile)
	n.open(n.page, last, placed)
	close(n.ready)
	// To each page, as an event (web/src/window.js).
	go watchAccent(func(color string) {
		for _, window := range n.app.Window.GetAll() {
			tell(window, "accent", color)
		}
	})

	stop := make(chan struct{})
	go watchThread(application.InvokeAsync, 5*time.Second, 4*time.Second, stop)
	if err := n.app.Run(); err != nil {
		log.Println("window:", err)
	}
	n.ended.Store(true)
	close(stop)
	log.Print("the last window has gone")
}

// asked does what a page asks of its window (web/src/window.js), as a
// browser's page does with window.close() and document.title.
func (n *native) asked(window application.Window, msg string, from *application.OriginInfo) {
	if from == nil || !ours(from.TopOrigin) && !ours(from.Origin) {
		return
	}
	ask, rest, _ := strings.Cut(msg, ":")
	switch ask {
	case "close":
		log.Print("the page asks to close its window")
		window.Close()
	case "fullscreen":
		window.ToggleFullscreen()
	case "zoom":
		window.SetZoom(zoomed(window.GetZoom(), rest))
	case "minimize":
		window.Minimise()
	case "maximize":
		window.ToggleMaximise()
	case "drag":
		platformDrag(window)
	case "window-menu":
		platformWindowMenu(window)
	case "menu":
		var m popup
		if err := json.Unmarshal([]byte(rest), &m); err != nil {
			return
		}
		// The page's pixels are the window's, but for its zoom.
		zoom := window.GetZoom()
		m.X, m.Y, m.Width, m.Height = m.X*zoom, m.Y*zoom, m.Width*zoom, m.Height*zoom
		platformPopup(n.app, window, m)
	case "sessions":
		n.shown.set(raised{window}, strings.Split(rest, ","))
	case "new":
		n.openBeside(window, rest)
	case "drop":
		// A tab, let go of there: for the window whose tabs are
		// there, or a new one, under the pointer.
		var x, y int
		at, place, _ := strings.Cut(rest, ":")
		if _, err := fmt.Sscanf(at, "%d,%d", &x, &y); err != nil {
			return
		}
		for _, w := range n.app.Window.GetAll() {
			if b, ok := boundsOf(w); ok && w.ID() != window.ID() && b.overTabs(x, y) {
				tell(w, "take", place)
				w.Focus()
				return
			}
		}
		b, placed := boundsOf(window)
		b.X, b.Y = x-100, y-20
		n.open(pageFor(n.page, place), b, placed)
	case "title":
		window.SetTitle(rest)
	case "open":
		// A web link: in the user's browser, not a window of ours.
		if u, err := url.Parse(rest); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			n.app.Browser.OpenURL(u.String())
		}
	}
}

// openBeside opens a window at a place (see pageFor), a little down from
// another, and to the right.
func (n *native) openBeside(window application.Window, place string) application.Window {
	at, placed := boundsOf(window)
	at.X, at.Y = at.X+30, at.Y+30
	return n.open(pageFor(n.page, place), at, placed)
}

// open opens a window with a page launched so, on the screen where at says,
// if it's placed. It keeps where that is as it closes, for the next first one.
func (n *native) open(page url.Values, at Bounds, placed bool) application.Window {
	// Zoom, as in a browser: for the window, kept with its place. The page
	// asks for it, by its keys, and has Ctrl-wheel (web/src/text-size.js).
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
	window := n.app.Window.NewWithOptions(opts)
	platformShow(window)
	for _, event := range []events.WindowEventType{
		events.Common.WindowMaximise, events.Common.WindowUnMaximise, events.Common.WindowRestore,
		events.Common.WindowFullscreen, events.Common.WindowUnFullscreen, events.Common.WindowRuntimeReady,
	} {
		window.OnWindowEvent(event, func(*application.WindowEvent) { tellFrame(window) })
	}
	// A hook, which runs before the window goes, not a listener, which may
	// run after: listeners run concurrently with Wails' own, which
	// destroys the window.
	window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		log.Print("the window is closing")
		n.shown.set(raised{window}, nil)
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
		if err := saveWindow(n.config.WindowFile, b); err != nil {
			log.Println("keeping the window's place:", err)
		}
	})
	return window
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

// framing has each tellFrame say what is, not what was as another did.
var framing sync.Mutex

// tellFrame tells a window's page the state of the window, for the title bar,
// which the page draws: FrameState, in web/src/window.js.
func tellFrame(window application.Window) {
	framing.Lock()
	defer framing.Unlock()
	state := map[string]any{"maximized": window.IsMaximised(), "fullscreen": window.IsFullscreen()}
	maps.Copy(state, platformFrame(window))
	tell(window, "frame", state)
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
