package vt

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestReport(t *testing.T) {
	msg := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	for _, test := range []struct {
		data string
		want Report
		ok   bool
	}{
		{"state=working", Report{State: "working", Progress: -1}, true},
		{"state=working:progress=40:id=build/test", Report{State: "working", Progress: 40, ID: "build/test"}, true},
		{"state=blocked:kind=permission:app=terraform:msg=" + msg("Apply 3 changes?"), Report{State: "blocked", Kind: "permission", Progress: -1, Message: "Apply 3 changes?"}, true},
		{"state=done:msg=" + strings.TrimRight(msg("ok"), "="), Report{State: "done", Progress: -1, Message: "ok"}, true},
		// What isn't known is left out.
		{"state=blocked:kind=lunch:progress=150:new=1:junk", Report{State: "blocked", Progress: -1}, true},
		{"state = idle : state=done", Report{State: "done", Progress: -1}, true},
		{"state=done:title=" + msg("a\u202eb"), Report{State: "done", Progress: -1, Title: "ab"}, true},
		{"state=sleeping", Report{}, false},
		{"kind=auth", Report{}, false},
		{"state=done:id=a//b", Report{}, false},
		{"state=done:id=" + strings.Repeat("a/", 8) + "a", Report{}, false},
		{"state=done:msg=" + msg("two\nlines"), Report{}, false},
		{"state=done:msg=!!!", Report{}, false},
		{"state=done:title=" + msg(strings.Repeat("a", 193)), Report{}, false},
		{"state=done:x=" + strings.Repeat("a", 4096), Report{}, false},
		{"?", Report{}, false},
	} {
		var sc Scanner
		for p := []byte("\x1b]7501;" + test.data + "\x1b\\"); len(p) > 0; {
			n, found := sc.Next(p)
			if p = p[n:]; found != Seq {
				continue
			}
			if got, ok := sc.Seq.Report(); got != test.want || ok != test.ok {
				t.Errorf("%.60s: %+v, %v", test.data, got, ok)
			}
			if sc.Seq.ReportQuery() != (test.data == "?") {
				t.Errorf("%.60s: a query?", test.data)
			}
		}
	}
}
