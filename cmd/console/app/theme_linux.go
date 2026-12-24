//go:build purego && !nowails

package app

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/raggedy/console/cmd/console/app/gtk3"
)

// theme is the user's GTK 3 theme, if the windows have that look.
var theme desktopTheme

// A desktopTheme is a theme as a style sheet, which GTK 3 draws in a run of this
// program of its own.
type desktopTheme struct {
	mu    sync.Mutex // held as it's drawn, so all that asks after it waits
	css   []byte     // nil: GTK 3 isn't there, and the client's own is used, Adwaita
	drawn int        // how many times it has been
}

// draw starts to draw the theme, as it is by now.
func (t *desktopTheme) draw() {
	t.mu.Lock()
	go func() {
		defer t.mu.Unlock()
		began := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		self, _ := os.Executable()
		css, err := exec.CommandContext(ctx, self, gtk3.Command).Output()
		if err != nil {
			log.Printf("the GTK 3 theme wasn't drawn: %v", err)
			css = nil
		} else {
			log.Printf("the GTK 3 theme was drawn in %v", time.Since(began).Round(time.Millisecond))
		}
		t.css = css
		t.drawn++
	}()
}

// current is the style sheet, and which it is.
func (t *desktopTheme) current() (css []byte, drawn int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.css, t.drawn
}

// dark is whether it's a dark one, as it says itself (gtk3.Command).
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
