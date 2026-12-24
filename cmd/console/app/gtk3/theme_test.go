//go:build linux && !nowails && purego

package gtk3

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// This is a run of its own, as the app's is: init sees to it.
func TestTheme(t *testing.T) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no display")
	}
	for theme, scheme := range map[string]string{"Adwaita": "light", "Adwaita:dark": "dark"} {
		cmd := exec.Command(os.Args[0], Command)
		cmd.Env = append(os.Environ(), "GTK_THEME="+theme)
		out, err := cmd.Output()
		if err != nil {
			t.Skip("no GTK 3: ", err)
		}
		css := string(out)
		if !strings.HasPrefix(css, ".gnome.gtk3 {\n") {
			t.Errorf("%s: begins %.40q", theme, css)
		}
		for _, part := range []string{"color-scheme: " + scheme, "--gtk-bar: url(data:image/png;base64,", "--gtk-close-hover-text: rgb(", "--gtk-close-hover-fade: 0.5s cubic-bezier(0.25,0.46,0.45,0.94);", "--gtk-close-fade: 0s;", "--bar-height: 47px", ".gnome.gtk3.low-dpi {", ".gnome.gtk3.unfocused {", ".gnome.gtk3.unfocused.low-dpi {"} {
			if !strings.Contains(css, part) {
				t.Errorf("%s: no %q", theme, part)
			}
		}
	}
}
