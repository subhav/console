//go:build !nowails && purego && linux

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

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// native shows the console in windows of the app's own, each the
// platform's web view (WebKitGTK): one with no browser
// around it, so its keys are all the console's. Its page is the client
// (Config.Client: the one built into this program), which Wails serves
// in-process (from one of nativeOrigins), and which connects to the app.
// // What's the platform's own is in native_linux.go. Wails has this only with the build
// tag purego: it finds the system's libraries as it runs, with no C compiler
// to build it. The tag nowails leaves it out, on any platform.
type native struct {
	config Config
	app    *application.App
	page   url.Values // what each page is launched with, besides its place
}

// newNative readies the app's windows, on the thread that is to run them.
// Nil: there's no web view here.
func newNative(c Config) *native {
	if err := noWebView(); err != nil {
		log.Printf("%v: opening a browser window", err)
		return nil
	}
	// Windows belong to the thread that made them, or the main one.
	runtime.LockOSThread()
	n := &native{config: c, page: url.Values{}}
	options := application.Options{
		Name:                        "Console",
		DisableDefaultSignalHandler: true, // the app's own: see Run
		LogLevel:                    slog.LevelWarn,
		Assets:                      application.AssetOptions{Handler: http.FileServerFS(c.Client)},
		RawMessageHandler:           n.asked,
	}
	platformApp(&options, n.page)
	n.app = application.New(options)
	platformMenu(n.app)
	return n
}

// run opens a window, on a page launched with what launch says, for the app
// at server (host:port), and others as their pages ask, and returns once all
// have closed.
func (n *native) run(server string, launch url.Values) {
	maps.Copy(n.page, launch)
	n.page.Set("server", server)
	n.open(pageFor(n.page, n.config.attaching()))
	// To each page, as an event (web/src/window.js).
	go watchAccent(func(color string) {
		for _, window := range n.app.Window.GetAll() {
			tell(window, "accent", color)
		}
	})

	if err := n.app.Run(); err != nil {
		log.Println("window:", err)
	}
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
	case "minimize":
		window.Minimise()
	case "maximize":
		window.ToggleMaximise()
	case "drag":
		platformDrag(window)
	case "copy":
		n.app.Clipboard.SetText(rest)
	case "new":
		n.open(pageFor(n.page, rest))
	case "title":
		window.SetTitle(rest)
	case "open":
		openAddress(rest) // a link's, not in a window of ours
	}
}

// open opens a window with a page launched so.
func (n *native) open(page url.Values) application.Window {
	opts := application.WebviewWindowOptions{
		Title: "Console", URL: "/#" + page.Encode(), Width: 900, Height: 600, MinWidth: 360, MinHeight: 240,
	}
	platformWindow(&opts)
	window := n.app.Window.NewWithOptions(opts)
	platformShow(window)
	for _, event := range []events.WindowEventType{
		events.Common.WindowMaximise, events.Common.WindowUnMaximise, events.Common.WindowRestore,
		events.Common.WindowFullscreen, events.Common.WindowUnFullscreen, events.Common.WindowRuntimeReady,
	} {
		window.OnWindowEvent(event, func(*application.WindowEvent) { tellFrame(window) })
	}
	return window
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
