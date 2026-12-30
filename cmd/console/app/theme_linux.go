//go:build purego && !nowails

package app

import (
	"bytes"
	"net/http"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// theme is the user's GTK theme, if the windows have GTK 3's look.
var theme desktopTheme

// A desktopTheme is a theme as a style sheet, which GTK draws (draw_linux.go).
type desktopTheme struct {
	mu    sync.Mutex // held as it's drawn, so all that asks after it waits
	css   []byte     // nil: the client's own is used, Adwaita, light or dark
	drawn int        // how many times it has been
	night bool       // whether it's dark

	dressing bool // wear is changing GTK's settings: on GTK's thread
}

// wear has GTK take the user's theme, or if light or dark is set, its light or its
// dark one, as themes have them: by the same name, or one with -dark after it. It
// draws that, and has the windows there are be in it. The page is in Adwaita if the
// theme has no such other. On GTK's thread.
func (t *desktopTheme) wear(appearance string) {
	const name = "gtk-theme-name"
	t.dressing = true
	gtk.resetSetting(gtk.settingsDefault(), name)
	preferDark(appearance)
	if appearance != "" {
		var v gvalue
		gtk.valueInit(&v, gtypeString)
		gtk.valueSetString(&v, strings.TrimSuffix(settingString(name), "-dark"))
		gtk.objectSetProperty(gtk.settingsDefault(), name, &v)
		gtk.valueUnset(&v)
	}
	t.dressing = false
	t.draw(appearance)
	if application.Get() == nil {
		return // there are no windows yet
	}
	go func() {
		dark := t.dark()
		application.InvokeSync(func() { beDark(dark) })
		tellFrames()
	}()
}

// draw draws the theme, as it is now: on GTK's thread, but for the rest of it,
// which is most.
func (t *desktopTheme) draw(appearance string) {
	t.mu.Lock()
	sheets := drawTheme()
	go func() {
		defer t.mu.Unlock()
		t.css = writeTheme(sheets)
		t.night = bytes.Contains(t.css, []byte("color-scheme: dark")) // as it says itself
		if appearance != "" && t.night != (appearance == "dark") {
			t.css, t.night = nil, !t.night
		}
		t.drawn++
	}()
}

// current is the style sheet, and how many have been drawn.
func (t *desktopTheme) current() (css []byte, drawn int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.css, t.drawn
}

// dark is whether it's a dark one.
func (t *desktopTheme) dark() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.night
}

// over serves the client's files, but with this for its theme.
func (t *desktopTheme) over(client http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/static/platform/gtk3-theme.css" {
			if css, _ := t.current(); css != nil {
				w.Header().Set("Content-Type", "text/css")
				w.Write(css)
				return
			}
		}
		client.ServeHTTP(w, r)
	})
}
