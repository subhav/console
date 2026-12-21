package app

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

// accentColor is the accent color the user chose in Windows, as CSS has it
// (#0078d4), here or in WSL; or "", for the console's own. A browser tells it
// only to installed web apps, so the app does, and its windows look the
// same in a browser as in a WebView2.
func accentColor() string {
	reg, err := exec.LookPath("reg.exe")
	if err != nil {
		// WSL can be set to leave Windows' folders out of PATH.
		if reg = "/mnt/c/Windows/System32/reg.exe"; !fileExists(reg) {
			return "" // not Windows
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, reg, "query", `HKCU\Software\Microsoft\Windows\DWM`, "/v", "AccentColor")
	quiet(cmd)
	out, err := cmd.CombinedOutput()
	color := parseAccent(string(out))
	if color == "" {
		log.Printf("no accent color from Windows: %v %s", err, bytes.TrimSpace(out))
	}
	return color
}

var accentValue = regexp.MustCompile(`AccentColor\s+REG_DWORD\s+0x([0-9a-fA-F]+)`)

// parseAccent reads the color from what reg.exe says: a number, whose bytes
// are alpha, blue, green and red.
func parseAccent(out string) string {
	m := accentValue.FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	v, err := strconv.ParseUint(m[1], 16, 32)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", v&0xff, v>>8&0xff, v>>16&0xff)
}
