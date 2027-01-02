//go:build !nowails && (windows || (purego && (linux || darwin)))

package app

import (
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"runtime"
	"slices"
	"strconv"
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
// in this process, with what it asks of the app (server.handler); a console's
// connection is one of Wails' streams (server.serve). So nothing's on a port.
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
	server *server
	page   launch        // what each page is launched with, besides its place
	ready  chan struct{} // closed once the first window is there
	ended  atomic.Bool   // the last has gone
	text   atomic.Int64  // Bounds.Text, as last changed in any
	// appearance is whether the windows are light or dark, as set, or "" for as
	// the system is.
	appearance atomic.Value
	carry      carry
}

// newNative readies the app's windows, on the thread that is to run them.
// Nil: there's no web view here. If an app is running that can open the
// window, it's asked to, and this process exits.
func newNative(c Config, s *server) *native {
	if err := noWebView(); err != nil {
		log.Printf("%v: opening a browser window", err)
		return nil
	}
	// Windows belong to the thread that made them, or the main one.
	runtime.LockOSThread()
	n := &native{config: c, server: s, ready: make(chan struct{})}
	options := application.Options{
		Name:                        "Raggedy Console",
		DisableDefaultSignalHandler: true, // the app's own: see Run
		LogLevel:                    slog.LevelWarn,
		Assets:                      application.AssetOptions{Handler: s.handler()},
		RawMessageHandler:           n.asked,
	}
	appearance := s.settings.app().Appearance
	n.appearance.Store(appearance)
	platformAppearance(appearance, nil)
	platformApp(&options, &n.page)
	if s.settings.app().experimentOn("srgb") {
		// WebView2 is told that the screen is sRGB, so it doesn't convert colors for
		// one that shows more. Most Windows apps don't, and look stronger beside it.
		options.Windows.AdditionalBrowserArgs = []string{"--force-color-profile=srgb"}
	}
	n.app = n.join(options)
	s.settings.used = append(s.settings.used, n.use)
	if runtime.GOOS == "windows" { // elsewhere the system sees to it
		n.app.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) {
			n.appear(n.appearance.Load().(string))
		})
	}
	n.app.HandleStream("session", func(c *application.StreamConn) { s.serve(c) })
	platformMenu(n.app)
	return n
}

// run opens a window, launched with page, and others as
// their pages ask, and returns once all have closed.
func (n *native) run(page launch) {
	page.Material = n.page.Material // which platformApp says
	n.page = page
	last, placed := loadWindow(windowFile())
	n.text.Store(int64(last.Text))
	n.open(n.page.withPlace(n.config.first()), last, placed)
	close(n.ready)
	// To each page, as an event (web/src/app/window.js).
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

// use has the system draw its part of the windows as the settings say: the page
// sees to its own.
func (n *native) use(s appSettings) {
	if n.appearance.Swap(s.Appearance) != s.Appearance {
		n.appear(s.Appearance)
	}
}

func (n *native) appear(appearance string) {
	application.InvokeAsync(func() { platformAppearance(appearance, n.app.Window.GetAll()) })
}

// asked does what a page asks of its window (web/src/app/window.js), as a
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
	case "frame":
		tellFrame(window)
	case "text":
		size, _ := strconv.Atoi(rest)
		n.text.Store(int64(size))
	case "minimize":
		window.Minimise()
	case "maximize":
		window.ToggleMaximise()
	case "drag":
		platformDrag(window)
	case "copy":
		n.app.Clipboard.SetText(rest)
	case "title-click":
		platformTitleClick(window, rest)
	case "menu":
		var m popup
		if err := json.Unmarshal([]byte(rest), &m); err != nil {
			return
		}
		platformPopup(n.app, window, m)
	case "sessions":
		n.server.sessions.shown.set(raised{window}, strings.Split(rest, ","))
	case "new":
		n.openBeside(window, parsePlace(rest))
	case "settings":
		n.openSettings(window)
	case "carry":
		var c carried
		if err := json.Unmarshal([]byte(rest), &c); err != nil {
			return
		}
		n.carried(window, c)
	case "picture":
		var p tabPicture
		if err := json.Unmarshal([]byte(rest), &p); err != nil {
			return
		}
		if err := platformPicture(p); err != nil {
			log.Print(err)
			return
		}
		tell(window, "pictured", p.N)
	case "title":
		window.SetTitle(rest)
	case "open":
		openAddress(rest) // a link's, not in a window of ours
	}
}

// carried is a tab dragged out of a window's strip, as its page says.
type carried struct {
	N       int    `json:"n"`   // which message about it this is: Wails doesn't keep them in order
	Out     bool   `json:"out"` // false: it's back, or put aside
	Dropped bool   `json:"dropped"`
	Apart   bool   `json:"apart"` // it's for the app to draw
	X       int    `json:"x"`     // the pointer, from the window's corner
	Y       int    `json:"y"`
	Held    point  `json:"held"` // and from the tab's
	Label   string `json:"label"`
	Place   string `json:"place"`
}

type point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// tabPicture is one of a tab that's about to be dragged out of its window.
type tabPicture struct {
	N     int     `json:"n"` // which, for the page to know that it's here
	PNG   []byte  `json:"png"`
	X     int     `json:"x"` // where in it the pointer has it
	Y     int     `json:"y"`
	Scale float64 `json:"scale"` // pixels to one of the page's
}

// offer is a tab dragged over a window, as its page is told: Offer, in
// web/src/app/app-protocol.d.ts.
type offer struct {
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Held  point  `json:"held"`
	Label string `json:"label"`
	Place string `json:"place"`
}

// carry is what windows know of a tab dragged from one of them.
type carry struct {
	sync.Mutex
	from uint               // the window it's from
	n    int                // the last message about it
	over application.Window // which shows it, as it would have it; or nil
}

// carried has the window whose tabs are under the pointer show a tab dragged
// from another; and once it's dropped, take it, or if there's none, opens one there.
func (n *native) carried(window application.Window, c carried) {
	n.carry.Lock()
	defer n.carry.Unlock()
	if window.ID() == n.carry.from && c.N < n.carry.n {
		return
	}
	n.carry.from, n.carry.n = window.ID(), c.N

	left, top := window.Position()
	x, y := left+c.X, top+c.Y
	var over application.Window
	var at point
	if c.Out {
		for _, w := range n.app.Window.GetAll() {
			if w.ID() == window.ID() || w.Name() == settingsWindow || w.IsMinimised() {
				continue
			}
			if p, ok := tabsAt(w, x, y); ok {
				over, at = w, p
				break
			}
		}
	}
	if was := n.carry.over; was != nil && (over == nil || over.ID() != was.ID()) {
		tell(was, "offer", nil)
	}
	n.carry.over = over
	if over != nil {
		tell(over, "offer", offer{at.X, at.Y, c.Held, c.Label, c.Place})
	}
	platformFloat(window, c.Out && c.Apart && over == nil && !c.Dropped)
	if !c.Dropped {
		return
	}
	n.carry.over = nil
	if over != nil {
		tell(over, "take", c.Place)
		over.Focus()
		return
	}
	b, placed := n.boundsOf(window)
	b.X, b.Y = x-100, y-20
	n.open(n.page.withPlace(parsePlace(c.Place)), b, placed)
}

// tabsAt reports whether a place on the screen, where the pointer is, is over
// a window's tabs, and where in the window.
func tabsAt(window application.Window, x, y int) (point, bool) {
	if at, over, known := platformOverTabs(window); known {
		return at, over
	}
	var b Bounds
	b.X, b.Y = window.Position()
	b.Width, b.Height = window.Size()
	return point{x - b.X, y - b.Y}, b.overTabs(x, y)
}

// openBeside opens a window at a place, a little down from
// another, and to the right.
func (n *native) openBeside(window application.Window, to place) application.Window {
	at, placed := n.boundsOf(window)
	if window.Name() == settingsWindow { // no console's size
		at, placed = loadWindow(windowFile())
	}
	at.X, at.Y = at.X+30, at.Y+30
	return n.open(n.page.withPlace(to), at, placed)
}

// open opens a window with a page launched so, on the screen where at says,
// if it's placed. It keeps where that is as it closes, for the next first one.
func (n *native) open(page launch, at Bounds, placed bool) application.Window {
	page.Text = at.Text
	opts := application.WebviewWindowOptions{
		Title: "Raggedy Console", URL: "/#" + page.query().Encode(), Width: 900, Height: 600, MinWidth: 360, MinHeight: 240,
	}
	opts.Windows.Theme = platformTheme()
	platformWindow(&opts)
	if placed {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y, opts.Width, opts.Height = at.X, at.Y, at.Width, at.Height
		if at.Maximized {
			opts.StartState = application.WindowStateMaximised
		}
	}
	window := n.app.Window.NewWithOptions(opts)
	platformShow(window)
	keepTold(window)
	// A hook, which runs before the window goes, not a listener, which may
	// run after: listeners run concurrently with Wails' own, which
	// destroys the window.
	window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		log.Print("the window is closing")
		n.server.sessions.shown.set(raised{window}, nil)
		b, ok := n.boundsOf(window)
		if !ok {
			// Its place as it was, to go back to.
			text := b.Text
			b = at
			b.Text = text
			if window.IsMaximised() {
				b.Maximized = placed
			}
		}
		if err := saveWindow(windowFile(), b); err != nil {
			log.Println("keeping the window's place:", err)
		}
	})
	return window
}

// settingsWindow names the settings' window, among the consoles'.
const settingsWindow = "settings"

// openSettings opens the settings' window (web/src/app/settings-window.js), over
// one that asks for it, or brings it to the front. It's a plain window: its frame
// is the system's, on every platform.
func (n *native) openSettings(over application.Window) {
	if window, ok := n.app.Window.GetByName(settingsWindow); ok {
		raised{window}.show()
		return
	}
	const width, height = 680, 480
	opts := application.WebviewWindowOptions{
		Name: settingsWindow, Title: "Settings", URL: "/?settings#" + n.page.withPlace(place{}).query().Encode(), Width: width, Height: height, MinWidth: 480, MinHeight: 240,
		MinimiseButtonState: application.ButtonDisabled, MaximiseButtonState: application.ButtonDisabled,
	}
	opts.Windows.Theme = platformTheme()
	if at, placed := n.boundsOf(over); placed {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y = at.X+(at.Width-width)/2, at.Y+40
	}
	keepTold(n.app.Window.NewWithOptions(opts))
}

// keepTold tells a window's page the state of the window, whenever that changes:
// it asks for what it is to begin with.
func keepTold(window application.Window) {
	for _, event := range []events.WindowEventType{
		events.Common.WindowMaximise, events.Common.WindowUnMaximise, events.Common.WindowRestore,
		events.Common.WindowFullscreen, events.Common.WindowUnFullscreen,
	} {
		window.OnWindowEvent(event, func(*application.WindowEvent) { tellFrame(window) })
	}
}

// popup is a menu a page asks for (web/src/app/window.js), of the system's: under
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
	w.show()
	tell(w.Window, "show", session)
}

func (w raised) show() {
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Focus()
}

// nativeOrigins are where a window's page is from: Wails', on Windows and
// elsewhere.
var nativeOrigins = []string{"http://wails.localhost", "wails://localhost"}

// ours reports whether a URL, or an origin, is of a window's page.
func ours(url string) bool {
	return slices.ContainsFunc(nativeOrigins, func(o string) bool { return strings.HasPrefix(url+"/", o+"/") })
}

// frame is the state of a window: Frame, in web/src/app/app-protocol.d.ts, which says
// what each is.
type frame struct {
	Maximized   bool    `json:"maximized"`
	Fullscreen  bool    `json:"fullscreen"`
	Contrast    bool    `json:"contrast"`
	Steady      bool    `json:"steady"`
	EnergySaver bool    `json:"energySaver"`
	Active      *bool   `json:"active,omitempty"`
	Theme       int     `json:"theme,omitempty"`
	Mono        string  `json:"mono,omitempty"`
	Buttons     *string `json:"buttons,omitempty"`
}

// framing has each tellFrame say what is, not what was as another did.
var framing sync.Mutex

// tellFrame tells a window's page the state of the window, for the title bar,
// which the page draws.
func tellFrame(window application.Window) {
	framing.Lock()
	defer framing.Unlock()
	state := frame{Maximized: window.IsMaximised(), Fullscreen: window.IsFullscreen()}
	platformFrame(window, &state)
	tell(window, "frame", state)
}

// tellFrames tells every window's page.
func tellFrames() {
	for _, window := range application.Get().Window.GetAll() {
		tellFrame(window)
	}
}

// tell sends a window's page an event (web/src/app/window.js).
func tell(window application.Window, event string, detail any) {
	b, err := json.Marshal(detail)
	if err != nil {
		return
	}
	window.ExecJS(fmt.Sprintf(`dispatchEvent(new CustomEvent(%q, {detail: %s}))`, event, b))
}

// boundsOf is where a window is, and its text's size. False: it's maximized,
// minimized or full screen, so only the size is known, not its place.
func (n *native) boundsOf(window application.Window) (Bounds, bool) {
	b := Bounds{Text: int(n.text.Load())}
	if window.IsMinimised() || window.IsMaximised() || window.IsFullscreen() {
		return b, false
	}
	b.X, b.Y = window.Position()
	b.Width, b.Height = window.Size()
	return b, true
}
