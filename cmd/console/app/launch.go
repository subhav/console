package app

import (
	"net/url"
	"strconv"
)

// A launch is what a page is launched with, in its address: Launch, in
// web/src/app-protocol.d.ts, which says what each is.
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

// A place is where a console's shell is, or starts, as pages name it: Place,
// in web/src/app-protocol.d.ts.
type place struct {
	Host    string // see hosts.go
	To      string // what to call it
	Dir     string
	Shell   string
	Session string // to attach to, instead; or "all"
	Agent   string // instead of a shell, an agent's conversation, or "new"
}

// query is l as launch.js reads it, with the token even if there's none.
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

// at is l for a page at a place, if there's one that's asked for; with the accent
// color as it is now, if it has that.
func (l launch) at(p place) launch {
	if p != (place{}) {
		l.Place = p
	}
	if l.Accent != "" {
		l.Accent = accentColor()
	}
	return l
}

func (p place) query() url.Values {
	q := url.Values{}
	for name, value := range map[string]string{"host": p.Host, "to": p.To, "dir": p.Dir, "shell": p.Shell, "session": p.Session, "agent": p.Agent} {
		if value != "" {
			q.Set(name, value)
		}
	}
	return q
}

// placeOf is the place that query, or a page's placeQuery, made this of.
func placeOf(query string) place {
	q, _ := url.ParseQuery(query)
	return place{Host: q.Get("host"), To: q.Get("to"), Dir: q.Get("dir"), Shell: q.Get("shell"), Session: q.Get("session"), Agent: q.Get("agent")}
}
