//go:build purego && !nowails

package app

import (
	"flag"
	"os"
	"runtime"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the client's theme, web/static/platform/gtk3-theme.css")

// GTK's own theme, Adwaita, light and dark: which is the client's too, for where
// the user's can't be drawn.
func TestDrawTheme(t *testing.T) {
	if err := noWebView(); err != nil {
		t.Skip(err)
	}
	runtime.LockOSThread()
	gtk.setenv("GTK_CSS_DEBUG", "1", 1)
	if !gtk.initCheck() {
		t.Skip("no display")
	}
	adwaita := map[string]string{}
	for scheme, dark := range map[string]bool{"light": false, "dark": true} {
		beDark(dark)
		css := string(writeTheme(drawTheme()))
		for _, part := range []string{
			"color-scheme: " + scheme, "--gtk-bar: url(data:image/png;base64,", "--gtk-close-hover-text: rgb(", "--gtk-button-fade: 0.", "--bar-height: 47px",
			".gnome.gtk3 {", ".gnome.gtk3.low-dpi {", ".gnome.gtk3.unfocused {", ".gnome.gtk3.unfocused.low-dpi {",
		} {
			if !strings.Contains(css, part) {
				t.Errorf("%s: no %q", scheme, part)
			}
		}
		adwaita[scheme] = css
	}
	if *update {
		// Which of the two is for the page to say, as it knows what the user has set.
		page := func(css, scheme string) string { return strings.ReplaceAll(css, "  color-scheme: "+scheme+";\n", "") }
		css := "/* Adwaita, as GTK draws it, for gtk3.css. From cmd/console/app:\n   go test -tags purego -run TestDrawTheme -update */\n" +
			page(adwaita["light"], "light") + strings.ReplaceAll(page(adwaita["dark"], "dark"), ".gnome.gtk3", ".gnome.gtk3.dark")
		if err := os.WriteFile("../../../web/static/platform/gtk3-theme.css", []byte(css), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
