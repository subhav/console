package app

import (
	"net/url"
	"strconv"
)

// A launch is what the app tells a page as it opens it, in the page's address.
// It's Launch in web/src/app/app-protocol.d.ts, which explains each field.
type launch struct {
	Token    string
	App      string // "window" or "tab", for a browser's
	Local    string
	Accent   string
	Material string
	GTK3     bool
	Contrast bool
	VSCode   bool
	Text     int
	Place    place
}

// A place says where a console's shell is, or where to start one. It's Place in
// web/src/app/app-protocol.d.ts.
type place struct {
	Host    string // see hosts.go
	To      string // what to call it
	Dir     string
	Shell   string
	Run     string // a command to run first
	Session string // to attach to, instead; or "all"
	Agent   string // instead of a shell, an agent's conversation, or "new"
}

// query encodes l for a page's address, leaving out what's empty, but for the
// token: launch.js looks for that to tell that there's a launch at all.
func (l launch) query() url.Values {
	q := l.Place.query()
	q.Set("token", l.Token)
	for name, value := range map[string]string{"app": l.App, "local": l.Local, "accent": l.Accent, "material": l.Material} {
		if value != "" {
			q.Set(name, value)
		}
	}
	for name, is := range map[string]bool{"gtk3": l.GTK3, "contrast": l.Contrast, "vscode": l.VSCode} {
		if is {
			q.Set(name, "")
		}
	}
	if l.Text > 0 {
		q.Set("text", strconv.Itoa(l.Text))
	}
	return q
}

// withPlace returns l for a page at p, or where l already says if p is empty.
// The accent color is read again, as the user may have changed it.
func (l launch) withPlace(p place) launch {
	if p != (place{}) {
		l.Place = p
	}
	if l.Accent != "" {
		l.Accent = accentColor()
	}
	return l
}

// query encodes p, leaving out what's empty.
func (p place) query() url.Values {
	q := url.Values{}
	for name, value := range map[string]string{"host": p.Host, "to": p.To, "dir": p.Dir, "shell": p.Shell, "run": p.Run, "session": p.Session, "agent": p.Agent} {
		if value != "" {
			q.Set(name, value)
		}
	}
	return q
}

// parsePlace decodes a place's query, from place.query or a page's placeQuery.
func parsePlace(query string) place {
	q, _ := url.ParseQuery(query)
	return place{Host: q.Get("host"), To: q.Get("to"), Dir: q.Get("dir"), Shell: q.Get("shell"), Run: q.Get("run"), Session: q.Get("session"), Agent: q.Get("agent")}
}
