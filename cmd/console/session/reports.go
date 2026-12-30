package session

import (
	"cmp"
	"slices"
	"strings"

	"github.com/raggedy/console/cmd/console/session/protocol"
	"github.com/raggedy/console/internal/vt"
)

// reports are what the terminal's programs say they're doing (vt.Report): the
// last of each ID, from the one said longest ago. A program can say of parts of
// what it does, as an agent of others it has started; the user is told of the
// one that matters most.
type reports []report

type report struct {
	vt.Report
	since int64 // when its state began, in ms since the epoch
}

// maxReports is how many are kept.
const maxReports = 256

// byNeed are their states, from what most needs the user.
var byNeed = []string{"blocked", "working", "error", "done", "idle"}

// add takes a report, and says whether that changed anything.
func (rs *reports) add(r vt.Report) bool {
	if r.State == "clear" {
		return rs.drop(func(old report) bool {
			return r.ID == "" || old.ID == r.ID || strings.HasPrefix(old.ID, r.ID+"/")
		})
	}
	now := report{r, now()}
	if i := slices.IndexFunc(*rs, func(old report) bool { return old.ID == r.ID }); i >= 0 {
		old := (*rs)[i]
		if old.Report == r {
			return false
		}
		if old.State == r.State {
			now.since = old.since
		}
		*rs = slices.Delete(*rs, i, i+1)
	} else if len(*rs) == maxReports {
		*rs = slices.Delete(*rs, 0, 1)
	}
	*rs = append(*rs, now)
	return true
}

// ended drops what can't be so once the program has ended.
func (rs *reports) ended() bool {
	return rs.drop(func(r report) bool { return r.State != "done" && r.State != "error" })
}

// seen drops how things ended, as the user has gone on.
func (rs *reports) seen() bool {
	return rs.drop(func(r report) bool { return r.State == "done" || r.State == "error" })
}

func (rs *reports) drop(which func(report) bool) bool {
	n := len(*rs)
	*rs = slices.DeleteFunc(*rs, which)
	return len(*rs) < n
}

// activity is what they come to, or none if there are none: the last of those
// that most need the user.
func (rs reports) activity() protocol.Activity {
	if len(rs) == 0 {
		return protocol.Activity{}
	}
	r := rs[len(rs)-1]
	for _, other := range slices.Backward(rs) {
		if slices.Index(byNeed, other.State) < slices.Index(byNeed, r.State) {
			r = other
		}
	}
	a := protocol.Activity{State: r.State, Text: cmp.Or(r.Message, r.Title), Since: r.since}
	if r.State == "blocked" {
		a.Kind = r.Kind
	}
	if r.Progress >= 0 {
		a.Progress = &r.Progress
	}
	return a
}

// reported tells clients what programs say they're doing, if it changed.
func (s *Session) reported(changed bool) {
	if changed {
		s.emit(s.reports.activity())
	}
}
