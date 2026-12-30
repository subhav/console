package vt

import (
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A Report is what a program says it's doing, for a terminal to show where the
// user isn't looking: the Program Status Protocol, OSC 7501
// (https://www.superlogical.com/rex/docs/build/program-status).
type Report struct {
	State    string // "idle", "working", "blocked", "done", "error", or "clear", which takes it back
	ID       string // what it's of, "build/test", or "" for the program itself
	Kind     string // if blocked, on what: "permission", "question", "auth", or ""
	Progress int    // in percent, or -1 if it isn't known
	Title    string // of what it's of
	Message  string // a line on it
}

// ReportAnswer answers a program that asks whether the terminal knows the
// protocol, ReportQuery.
const ReportAnswer = "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"

const (
	maxReport       = 4096
	maxReportID     = 128
	maxReportLevels = 8
)

var reportID = regexp.MustCompile(`^[A-Za-z0-9_.+-]{1,32}(/[A-Za-z0-9_.+-]{1,32})*$`)

// ReportQuery reports whether seq asks whether the terminal knows the protocol:
// OSC 7501 ; ?
func (seq *Sequence) ReportQuery() bool {
	return seq.Kind == OSC && string(seq.Data) == "7501;?"
}

// Report is what seq reports, if it's a report that's to be heeded:
// OSC 7501 ; key=value : ... A reset of the terminal, ESC c, clears them all.
func (seq *Sequence) Report() (r Report, ok bool) {
	if seq.isESC('c') {
		return Report{State: "clear", Progress: -1}, true
	}
	body, ok := strings.CutPrefix(string(seq.Data), "7501;")
	if seq.Kind != OSC || !ok || seq.Truncated || seq.End-seq.Start > maxReport {
		return Report{}, false
	}
	r.Progress = -1
	for pair := range strings.SplitSeq(body, ":") {
		key, value, _ := strings.Cut(pair, "=")
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "state":
			r.State = value
		case "id":
			if len(value) > maxReportID || strings.Count(value, "/") >= maxReportLevels || !reportID.MatchString(value) {
				return Report{}, false
			}
			r.ID = value
		case "kind":
			r.Kind = ""
			switch value {
			case "permission", "question", "auth":
				r.Kind = value
			}
		case "progress":
			r.Progress = -1
			if n, err := strconv.Atoi(value); err == nil && n >= 0 && n <= 100 {
				r.Progress = n
			}
		case "title":
			if r.Title, ok = reportText(value, 192); !ok {
				return Report{}, false
			}
		case "msg":
			if r.Message, ok = reportText(value, 2048); !ok {
				return Report{}, false
			}
		}
	}
	switch r.State {
	case "idle", "working", "blocked", "done", "error", "clear":
		return r, true
	}
	return Report{}, false
}

// reportText is a text in a report, of at most so many bytes, without what
// can't be seen, or turns the text around it. One with controls isn't heeded.
func reportText(encoded string, most int) (string, bool) {
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil || len(data) > most || !utf8.Valid(data) {
		return "", false
	}
	text := string(data)
	if strings.ContainsFunc(text, unicode.IsControl) {
		return "", false
	}
	return strings.Map(func(c rune) rune {
		if unicode.Is(unicode.Cf, c) && c != '\u200d' { // which joins emoji
			return -1
		}
		return c
	}, text), true
}
