package conhost

import (
	"testing"
	"unsafe"
)

// TestLayout has where things are in the headers that condrv.go names, for 64 bits.
func TestLayout(t *testing.T) {
	var (
		m  message
		c  completion
		cn connectInfo
		r  readConsoleArgs
		f  fillOutputArgs
		s  screenInfoArgs
		sc scrollArgs
	)
	for _, tt := range []struct {
		name      string
		got, want uintptr
	}{
		{"descriptor", unsafe.Sizeof(m.descriptor), 40},
		{"descriptor.function", unsafe.Offsetof(m.function), 24},
		{"message.body", unsafe.Offsetof(m.body), 40},
		{"operation", unsafe.Sizeof(operation{}), 24},
		{"completion", unsafe.Sizeof(c), 40},
		{"completion.data", unsafe.Offsetof(c.data), 24},
		{"connection", unsafe.Sizeof(connection{}), 24},
		{"connectInfo", unsafe.Sizeof(cn), 1340},
		{"connectInfo.group", unsafe.Offsetof(cn.group), 28},
		{"connectInfo.consoleApp", unsafe.Offsetof(cn.consoleApp), 32},
		{"getConsoleInputArgs", unsafe.Sizeof(getConsoleInputArgs{}), 8},
		{"readConsoleArgs.n", unsafe.Offsetof(r.n), 16},
		{"fillOutputArgs.element", unsafe.Offsetof(f.element), 8},
		{"fillOutputArgs.n", unsafe.Offsetof(f.n), 12},
		{"screenInfoArgs", unsafe.Sizeof(s), 92},
		{"screenInfoArgs.window", unsafe.Offsetof(s.window), 14},
		{"screenInfoArgs.popup", unsafe.Offsetof(s.popup), 22},
		{"scrollArgs.to", unsafe.Offsetof(sc.to), 18},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: %d, not %d", tt.name, tt.got, tt.want)
		}
	}
}
