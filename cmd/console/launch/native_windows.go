package launch

import (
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

	"github.com/raggedy/console/web"
)

// pageOrigin is where Wails serves a window's own page from, in-process:
// no server, and no port.
const pageOrigin = "http://wails.localhost"

// nativeWindow shows the console in a window of the launcher's own, a
// WebView2: one with no browser around it, so its keys are all the
// console's. Its page is the client built into this program, which connects
// to the server at server (host:port) with token: the page always matches
// the window, whatever the server's version. It returns once the window has
// closed, or once done closes (the server has gone), which closes it. It
// keeps the window's place itself, not through the page as a browser's
// window does. False: there's no WebView2 here, so no window was opened.
func nativeWindow(server, token, windowFile string, done <-chan struct{}) bool {
	if !hasWebView2() {
		log.Print("no WebView2 runtime: opening a browser window")
		return false
	}
	page := "/#" + url.Values{"server": {server}, "token": {token}}.Encode()

	// Windows' windows belong to the thread that made them.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var app *application.App
	var window *application.WebviewWindow
	app = application.New(application.Options{
		Name:                        "Console",
		DisableDefaultSignalHandler: true, // the launcher's own: see Run
		LogLevel:                    slog.LevelWarn,
		Assets:                      application.AssetOptions{Handler: http.FileServerFS(web.FS)},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webviewDataDir(),
			// The page, from its own origin, connects to the server on
			// 127.0.0.1, which Chromium's Local Network Access checks
			// block as a public page reaching a private address. Edge
			// 159's WebView2 doesn't enforce them for this page (see
			// tools/webview2-test in commit 45b4841); a later one might.
			DisabledFeatures: []string{"LocalNetworkAccessChecks"},
		},
		// What the page asks of its window (web/src/main.js), as a
		// browser's page does with window.close() and document.title.
		RawMessageHandler: func(_ application.Window, msg string, from *application.OriginInfo) {
			if from == nil || (from.TopOrigin != pageOrigin && !strings.HasPrefix(from.TopOrigin, pageOrigin+"/")) {
				return
			}
			switch {
			case msg == "close":
				log.Print("the page asks to close its window")
				window.Close()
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
	opts := application.WebviewWindowOptions{Title: "Console", URL: page, Width: 900, Height: 600}
	last, placed := loadWindow(windowFile)
	if placed {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y, opts.Width, opts.Height = last.X, last.Y, last.Width, last.Height
		if last.Maximized {
			opts.StartState = application.WindowStateMaximised
		}
	}
	window = app.Window.NewWithOptions(opts)
	// A hook, which runs before the window goes, not a listener, which may
	// run after: listeners run concurrently with Wails' own, which
	// destroys the window.
	window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		log.Print("the window is closing")
		b := last
		switch {
		case window.IsMinimised() || window.IsFullscreen():
			return
		case window.IsMaximised():
			// Its place as it was before, to go back to.
			if !placed {
				return
			}
			b.Maximized = true
		default:
			b.X, b.Y = window.Position()
			b.Width, b.Height = window.Size()
			b.Maximized = false
		}
		if err := saveWindow(windowFile, b); err != nil {
			log.Println("keeping the window's place:", err)
		}
	})

	quit := make(chan struct{})
	defer close(quit)
	go func() {
		select {
		case <-done:
			app.Quit()
		case <-quit:
		}
	}()
	if err := app.Run(); err != nil {
		log.Println("window:", err)
	}
	log.Print("the window has gone")
	return true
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
