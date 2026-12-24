//go:build purego && !nowails

package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/raggedy/console/cmd/console/app/gtk3"
)

// theme is the user's GTK 3 theme, if the windows have that look.
var theme desktopTheme

// A desktopTheme is a theme as a style sheet, which GTK 3 draws in a run of this
// program of its own. The last one drawn is kept in the user's cache folder, so
// that's only done once a theme.
type desktopTheme struct {
	mu    sync.Mutex // held as it's drawn, so all that asks after it waits
	css   []byte     // nil: GTK 3 isn't there, and the client's own is used, Adwaita
	drawn int        // how many times it has been
}

// load starts to get the theme, of this name and with this font: as it was last
// drawn, if nothing it's drawn from has changed since, or drawn again.
func (t *desktopTheme) load(name, font string) {
	t.mu.Lock()
	go func() {
		defer t.mu.Unlock()
		t.drawn++
		stamp := themeStamp(name, font)
		if t.css = cachedTheme(stamp); t.css != nil {
			return
		}
		began := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		self, _ := os.Executable()
		css, err := exec.CommandContext(ctx, self, gtk3.Command).Output()
		if err != nil {
			log.Printf("the GTK 3 theme wasn't drawn: %v", err)
			return
		}
		log.Printf("the GTK 3 theme was drawn in %v", time.Since(began).Round(time.Millisecond))
		t.css = css
		cacheTheme(stamp, css)
	}()
}

// themeStamp is a comment to begin a theme's style sheet with, which is another
// once what it's drawn from is: this program, the theme's name and files, the
// user's own GTK 3 settings, and the font.
func themeStamp(name, font string) string {
	exe, _ := os.Executable()
	forced := os.Getenv("GTK_THEME") // "Adwaita:dark"
	if forced != "" {
		name, _, _ = strings.Cut(forced, ":")
	}
	is := sha256.New()
	fmt.Fprintln(is, name, forced, font, fileStamp(exe))

	// Where GTK 3 looks.
	home, _ := os.UserHomeDir()
	config, _ := os.UserConfigDir()
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local/share")
	}
	shared := os.Getenv("XDG_DATA_DIRS")
	if shared == "" {
		shared = "/usr/local/share:/usr/share"
	}
	themes := []string{filepath.Join(home, ".themes")}
	for _, dir := range append([]string{data}, filepath.SplitList(shared)...) {
		themes = append(themes, filepath.Join(dir, "themes"))
	}
	from := []string{filepath.Join(config, "gtk-3.0"), "/etc/gtk-3.0"}
	for _, dir := range themes {
		theirs, _ := filepath.Glob(filepath.Join(dir, name, "gtk-3.*"))
		from = append(from, theirs...)
	}
	for _, dir := range from {
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			fmt.Fprintln(is, fileStamp(filepath.Join(dir, f.Name())))
		}
	}
	return fmt.Sprintf("/* %x */\n", is.Sum(nil))
}

// themeCache is the file the last theme drawn is in.
func themeCache() (string, error) {
	dir, err := os.UserCacheDir()
	return filepath.Join(dir, "raggedy-console", "gtk3-theme.css"), err
}

// cachedTheme is the theme in the cache, if it has this stamp; or nil.
func cachedTheme(stamp string) []byte {
	path, err := themeCache()
	if err != nil {
		return nil
	}
	css, _ := os.ReadFile(path)
	if !bytes.HasPrefix(css, []byte(stamp)) {
		return nil
	}
	return css
}

// cacheTheme keeps a theme, whole or not at all. Without it, it's drawn at each
// launch.
func cacheTheme(stamp string, css []byte) {
	path, err := themeCache()
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.CreateTemp(filepath.Dir(path), "gtk3-theme-")
	if err != nil {
		return
	}
	_, err = f.WriteString(stamp + string(css))
	if f.Close() == nil && err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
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
