//go:build !nowails

package app

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	win "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// noWebView is why there's no WebView2 to show a page in, if there's none.
func noWebView() error {
	if !hasWebView2() {
		return errors.New("no WebView2 runtime")
	}
	return nil
}

func platformApp(opts *application.Options, page *launch) {
	opts.Windows = application.WindowsOptions{
		WebviewUserDataPath: webviewDataDir(),
		WndProcInterceptor:  dragging,
		// Windows 11's scrollbars, thin and over the page till pointed at,
		// unless Windows is set to always show them.
		// WebView2 has an option for them (ScrollBarStyle), which Wails
		// doesn't set; these are Chromium's own, which may go, and leave the
		// browser's. (Edge's msEdgeFluentOverlayScrollbar does nothing.)
		EnabledFeatures: []string{
			"OverlayScrollbar",
			// Chromium's fade after 750 ms, and then come back only to
			// scrolling, not the pointer: a million times that is never.
			"ScaleScrollbarAnimationTiming:fade_delay_scaling_factor/1000000",
		},
	}
	if mica() {
		page.Material = "mica"
	}
}

// platformWindow has the page draw the title bar, with its tabs in it
// (web/src/app/tabbar.js). Windows still gives the window its shadow and
// corners, and the page asks to move it (platformDrag). WebView2 can do that by
// itself (NonClientRegionSupport), but hung the window: see
// notes/window.md. Behind the tabs is Mica Alt, the material Windows
// has for a title bar with tabs, wherever the page is transparent.
func platformWindow(opts *application.WebviewWindowOptions) {
	opts.Frameless = true
	if mica() {
		opts.BackgroundType = application.BackgroundTypeTranslucent
		opts.Windows.BackdropType = application.Tabbed
	}
}

func platformShow(application.Window) {}

// dark is whether Windows is to draw windows dark, if that's set; or nil, for as
// its other apps are.
var dark atomic.Pointer[bool]

// platformAppearance has Windows draw its part of the windows light or dark: Mica,
// the shadow, and the title bar of the settings' window.
func platformAppearance(appearance string, windows []application.Window) {
	dark.Store(nil)
	if appearance == "light" || appearance == "dark" {
		dark.Store(new(appearance == "dark"))
	}
	for _, window := range windows {
		w32.SetTheme(uintptr(window.NativeWindow()), platformTheme() == application.Dark)
	}
}

// platformTheme is the one new windows are in. It's always said, never left to
// Wails, or it would have them follow the system from then on.
func platformTheme() application.Theme {
	if set := dark.Load(); set != nil && *set || set == nil && w32.IsCurrentlyDarkMode() {
		return application.Dark
	}
	return application.Light
}

// platformHandOff lets the app running bring the window it opens for this one
// to the front: Windows lets only the program the user has just started.
func platformHandOff() {
	const anyProcess = 0xffffffff // ASFW_ANY
	win.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(anyProcess)
}

// platformMenu is for a Mac's menu bar: a window's menu is in it, here.
func platformMenu(*application.App) {}

// platformPopup isn't asked for: the page draws its menus as WinUI does,
// which Windows' own, for a program such as this, don't look like.
func platformPopup(*application.App, application.Window, popup) {}

// platformFrame says whether Windows is saving energy. The title bar's buttons are
// always the same on Windows.
func platformFrame(_ application.Window, state *frame) {
	watchingEnergy.Do(watchEnergy)
	state.EnergySaver = batterySaver.Load() || energySaver.Load()
}

// mica reports whether Windows has it for the asking (Windows 11, from
// 22H2). Before that, Wails would blur what's behind the window instead.
func mica() bool { return w32.SupportsBackdropTypes() }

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
