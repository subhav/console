//go:build !windows

package app

import "testing"

func TestParseAccent(t *testing.T) {
	for out, want := range map[string]string{
		"\r\nHKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\DWM\r\n    AccentColor    REG_DWORD    0xffd47800\r\n\r\n": "#0078d4",
		"    AccentColor    REG_DWORD    0x1\r\n":                                   "#010000",
		"ERROR: The system was unable to find the specified registry key or value.": "",
		"": "",
	} {
		if got := parseAccent(out); got != want {
			t.Errorf("%q: %q, want %q", out, got, want)
		}
	}
}
