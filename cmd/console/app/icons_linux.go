package app

import (
	"bufio"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// desktopIcons is the client's files, but for the icons of the window's own
// buttons, which are those of the icon theme the user has in their desktop, as
// other apps' are. What the theme has none of is still the client's.
func desktopIcons(client fs.FS) fs.FS {
	return themed{client, sync.OnceValue(func() map[string]string { return findIcons(iconDirs(), gsetting("icon-theme")) })}
}

// iconFiles are the client's icons, in static/platform/gnome, by the names icon themes have for them.
var iconFiles = map[string]string{
	"sessions.svg":     "view-paged",
	"ports.svg":        "network-transmit-receive",
	"search.svg":       "system-search",
	"more.svg":         "open-menu",
	"new-tab.svg":      "tab-new",
	"close.svg":        "window-close",
	"chevron.svg":      "pan-down",
	"check.svg":        "object-select",
	"console.svg":      "utilities-terminal",
	"host.svg":         "computer",
	"disconnected.svg": "computer-fail",
	"minimize.svg":     "window-minimize",
	"maximize.svg":     "window-maximize",
	"restore.svg":      "window-restore",
	"dock-left.svg":    "sidebar-show",
	"star.svg":         "non-starred",
	"starred.svg":      "starred",
	"dock-right.svg":   "sidebar-show-right",
	"warning.svg":      "dialog-warning",
}

type themed struct {
	fs.FS
	icons func() map[string]string // the theme's files, by those of the client's they're in place of
}

func (t themed) Open(name string) (fs.File, error) {
	if dir, file := path.Split(name); dir == "static/platform/gnome/" {
		if icon, ok := t.icons()[file]; ok {
			if f, err := os.Open(icon); err == nil {
				return f, nil
			}
		}
	}
	return t.FS.Open(name)
}

// gsetting is one of the desktop's settings, for what GTK has none of its own; or
// "", if the desktop doesn't say.
func gsetting(name string) string {
	out, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", name).Output()
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(string(out)), "'")
}

// monoFont is the family of the user's font for code, "Ubuntu Mono"; or "", if
// the desktop doesn't say. It's of a size, too, but the console's is its own.
var monoFont = sync.OnceValue(func() string { return fontFamily(gsetting("monospace-font-name")) })

// fontFamily is the family of a font as Pango has it: "Ubuntu Mono 13".
func fontFamily(font string) string {
	at := strings.LastIndexByte(font, ' ')
	if at < 0 {
		return font
	}
	if _, err := strconv.ParseFloat(font[at+1:], 64); err != nil {
		return font
	}
	return font[:at]
}

// iconDirs is where icon themes are, the user's own first.
func iconDirs() []string {
	home, _ := os.UserHomeDir()
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local/share")
	}
	shared := os.Getenv("XDG_DATA_DIRS")
	if shared == "" {
		shared = "/usr/local/share:/usr/share"
	}
	dirs := []string{filepath.Join(home, ".icons")}
	for _, dir := range append([]string{data}, filepath.SplitList(shared)...) {
		dirs = append(dirs, filepath.Join(dir, "icons"))
	}
	return dirs
}

// findIcons finds iconFiles in a theme, or in those it inherits from: see
// the Icon Theme Specification.
func findIcons(dirs []string, theme string) map[string]string {
	found := map[string]string{}
	var seen []string
	var look func(theme string)
	look = func(theme string) {
		if theme == "" || slices.Contains(seen, theme) || len(found) == len(iconFiles) {
			return
		}
		seen = append(seen, theme)
		folders, inherits := readTheme(dirs, theme)
		for file, name := range iconFiles {
			for _, folder := range folders {
				for _, dir := range dirs {
					icon := filepath.Join(dir, theme, folder, name+"-symbolic.svg")
					if _, err := os.Stat(icon); err == nil && found[file] == "" {
						found[file] = icon
					}
				}
			}
		}
		for _, parent := range inherits {
			look(parent)
		}
	}
	look(theme)
	return found
}

// readTheme reads a theme's index: its folders, those for icons nearest 16
// pixels first, and the themes it inherits from.
func readTheme(dirs []string, theme string) (folders, inherits []string) {
	for _, dir := range dirs {
		f, err := os.Open(filepath.Join(dir, theme, "index.theme"))
		if err != nil {
			continue
		}
		defer f.Close()
		far := map[string]int{}
		section := ""
		for lines := bufio.NewScanner(f); lines.Scan(); {
			line := strings.TrimSpace(lines.Text())
			if name, ok := strings.CutPrefix(line, "["); ok {
				section = strings.TrimSuffix(name, "]")
				continue
			}
			key, value, _ := strings.Cut(line, "=")
			switch strings.TrimSpace(key) {
			case "Inherits":
				inherits = strings.Split(strings.TrimSpace(value), ",")
			case "Size":
				size, _ := strconv.Atoi(strings.TrimSpace(value))
				folders = append(folders, section)
				far[section] = max(size-16, 16-size)
			}
		}
		slices.SortStableFunc(folders, func(a, b string) int { return far[a] - far[b] })
		return folders, inherits
	}
	return nil, nil
}
