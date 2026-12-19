package session

import (
	"fmt"
	"testing"

	"github.com/raggedy/console/internal/shell"
)

func out(id int, stream, data string) shell.Event {
	return shell.Event{Kind: shell.Output, ID: id, Stream: stream, Data: data}
}

func TestKept(t *testing.T) {
	k := newKept(10)
	k.start(1)
	for _, e := range []shell.Event{
		out(0, "stdout", "shell's"), // not a command's
		out(1, "stdout", "a"), out(1, "stdout", "b"), out(1, "stderr", "c"),
		{Kind: shell.Screen, ID: 1, Alternate: true}, out(1, "stdout", "drawn"),
		{Kind: shell.Screen, ID: 1, Alternate: false}, out(1, "stdout", "d"),
		out(2, "stdout", "not started"),
	} {
		k.record(e)
	}
	if parts, end, ok := k.get(1, 0); !ok || fmt.Sprint(parts, end) != "[{stdout ab} {stderr c} {stdout d}] 4" {
		t.Errorf("1: %v %d %v", parts, end, ok)
	}
	if parts, end, _ := k.get(1, 1); fmt.Sprint(parts, end) != "[{stdout b} {stderr c} {stdout d}] 4" {
		t.Errorf("1 from 1: %v %d", parts, end)
	}
	if parts, end, _ := k.get(1, 4); len(parts) != 0 || end != 4 {
		t.Errorf("1 from its end: %v %d", parts, end)
	}
	if _, _, ok := k.get(2, 0); ok {
		t.Error("2 kept, though not started")
	}

	// Over the limit, older commands go first; one over it by itself, as a
	// whole, and nothing more of it is kept.
	k.start(2)
	k.record(out(2, "stdout", "1234567"))
	if _, _, ok := k.get(1, 0); ok {
		t.Error("1 still kept")
	}
	if parts, _, ok := k.get(2, 0); !ok || fmt.Sprint(parts) != "[{stdout 1234567}]" {
		t.Errorf("2: %v %v", parts, ok)
	}
	k.record(out(2, "stdout", "89ab"))
	k.record(out(2, "stdout", "c"))
	if _, _, ok := k.get(2, 0); ok || k.size != 0 {
		t.Errorf("2 kept over the limit, size %d", k.size)
	}
	k.start(3)
	k.record(out(3, "stdout", "x"))
	if parts, _, ok := k.get(3, 0); !ok || len(parts) != 1 {
		t.Errorf("3: %v %v", parts, ok)
	}
}
