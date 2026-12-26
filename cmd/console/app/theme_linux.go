//go:build purego && !nowails

package app

import (
	"bytes"
	"net/http"
	"sync"
)

// theme is the user's GTK theme, if the windows have GTK 3's look.
var theme desktopTheme

// A desktopTheme is a theme as a style sheet, which GTK draws (draw_linux.go).
type desktopTheme struct {
	mu    sync.Mutex // held as it's drawn, so all that asks after it waits
	css   []byte     // nil: it isn't drawn, and the client's own is used, Adwaita
	drawn int        // how many times it has been
}

// draw draws the theme, as it is now: on GTK's thread, but for the rest of it,
// which is most.
func (t *desktopTheme) draw() {
	t.mu.Lock()
	sheets := drawTheme()
	go func() {
		defer t.mu.Unlock()
		t.css = writeTheme(sheets)
		t.drawn++
	}()
}

// current is the style sheet, and how many have been drawn.
func (t *desktopTheme) current() (css []byte, drawn int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.css, t.drawn
}

// dark is whether it's a dark one, as it says itself.
func (t *desktopTheme) dark() bool {
	css, _ := t.current()
	return bytes.Contains(css, []byte("color-scheme: dark"))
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
