package session

import "github.com/raggedy/console/internal/shell"

// keptLimit bounds the output kept, for all commands together.
const keptLimit = 64 << 20

// Part is some of a command's output, from one stream.
type Part struct {
	Stream string `json:"stream"`
	Data   string `json:"data"`
}

// kept is the output of recent commands as the client was sent it, but for
// what a program drew on the alternate screen, so the client, which shows
// only the end of a long output, can show all of it. Older commands' are
// dropped first, and a command's that's over the limit by itself, as a
// whole: nothing more of it is kept.
type kept struct {
	limit int
	size  int
	order []int // IDs, oldest first
	byID  map[int]*keptOutput
}

type keptOutput struct {
	streams []string
	data    [][]byte
	size    int
	alt     bool
}

func newKept(limit int) *kept {
	return &kept{limit: limit, byID: make(map[int]*keptOutput)}
}

// start keeps command id's output from now.
func (k *kept) start(id int) {
	if k.byID[id] == nil {
		k.byID[id] = &keptOutput{}
		k.order = append(k.order, id)
	}
}

// record keeps what e adds to a command's output.
func (k *kept) record(e shell.Event) {
	o := k.byID[e.ID]
	if o == nil {
		return
	}
	switch e.Kind {
	case shell.Screen:
		o.alt = e.Alternate
	case shell.Output:
		if o.alt || e.Data == "" {
			return
		}
		if n := len(o.streams); n > 0 && o.streams[n-1] == e.Stream {
			o.data[n-1] = append(o.data[n-1], e.Data...)
		} else {
			o.streams = append(o.streams, e.Stream)
			o.data = append(o.data, []byte(e.Data))
		}
		o.size += len(e.Data)
		k.size += len(e.Data)
		for k.size > k.limit {
			k.size -= k.byID[k.order[0]].size
			delete(k.byID, k.order[0])
			k.order = k.order[1:]
		}
	}
}

// get is all of command id's output, if it's kept.
func (k *kept) get(id int) ([]Part, bool) {
	o := k.byID[id]
	if o == nil {
		return nil, false
	}
	parts := make([]Part, len(o.streams))
	for i, s := range o.streams {
		parts[i] = Part{s, string(o.data[i])}
	}
	return parts, true
}
