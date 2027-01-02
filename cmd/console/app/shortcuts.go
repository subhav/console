package app

import (
	"cmp"
	"log"
	"slices"
	"sync"
)

// A shortcut is an address the user has saved with a name, in the settings: it's
// Shortcut in web/src/app/settings.js. The page makes them, and opens them but for
// those asked for by console -shortcut, as from the taskbar's menu.
type shortcut struct {
	Name   string
	Host   string // what pages call it (place.To)
	Folder string
	Shell  string
	Run    string // a command to start with
}

func areShortcuts(all []shortcut) bool {
	return !slices.ContainsFunc(all, func(s shortcut) bool { return s.Name == "" || s.Folder == "" })
}

// shortcutPlace is where c's shortcut goes, or nowhere if there's none by its
// name. distros are WSL's.
func shortcutPlace(all []shortcut, c Config, distros []string) place {
	i := slices.IndexFunc(all, func(s shortcut) bool { return s.Name == c.Shortcut })
	if i < 0 {
		return place{}
	}
	s := all[i]
	here := localName(c)
	to := cmp.Or(s.Host, here)
	host := to
	switch {
	case to == here:
		host = thisHost
	case slices.Contains(distros, to):
		host = inDistro + to
	case to == windowsName && c.onWindows():
		host = windowsHost
	}
	return place{Host: host, To: to, Dir: s.Folder, Shell: s.Shell, Run: s.Run}
}

// watchShortcuts has the taskbar's menu for the app offer the shortcuts, if it has
// windows of its own: as the first page asks for the settings, and as they change.
func watchShortcuts(s *server, window bool) {
	if !window {
		return
	}
	var mu sync.Mutex
	var offered []string
	asked := false
	s.settings.used = append(s.settings.used, func(set appSettings) {
		var names []string
		for _, s := range set.Shortcuts {
			names = append(names, s.Name)
		}
		mu.Lock()
		defer mu.Unlock()
		if asked && slices.Equal(names, offered) {
			return
		}
		asked, offered = true, names
		if err := offerShortcuts(names); err != nil {
			log.Printf("the taskbar's menu can't have the shortcuts: %v", err)
		}
	})
}
